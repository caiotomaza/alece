package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"alece/internal/storage/sqlite"
)

const (
	maxAvatarUploadBytes = 5 << 20 // 5 MiB
	maxAvatarDimension   = 512
	maxAvatarSourceDim   = 4096
	maxAvatarSourcePixel = 16_777_216
)

var safeAvatarFilePattern = regexp.MustCompile(`^[a-f0-9]{32}\.png$`)

func (a *api) avatarsDir() string {
	if a.opts.DataDir == "" {
		return ""
	}
	return filepath.Join(a.opts.DataDir, "uploads", "avatars")
}

func (a *api) uploadAvatar(w http.ResponseWriter, r *http.Request) {
	u := a.identityRepo()
	user, err := u.Authenticate(r.Context(), sessionToken(r))
	if err != nil {
		http.Error(w, "Confira suas credenciais ou entre novamente.", http.StatusUnauthorized)
		return
	}
	if a.avatarsDir() == "" {
		http.Error(w, "Armazenamento de avatares indisponível.", http.StatusServiceUnavailable)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarUploadBytes+4096)
	var raw []byte
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxAvatarUploadBytes); err != nil {
			http.Error(w, "Imagem excede o limite de 5 MB.", http.StatusRequestEntityTooLarge)
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "Selecione um arquivo de imagem PNG ou JPEG.", http.StatusBadRequest)
			return
		}
		defer file.Close()
		raw, err = io.ReadAll(io.LimitReader(file, maxAvatarUploadBytes+1))
		if err != nil || len(raw) > maxAvatarUploadBytes {
			http.Error(w, "Imagem excede o limite de 5 MB.", http.StatusRequestEntityTooLarge)
			return
		}
	} else {
		raw, err = io.ReadAll(io.LimitReader(r.Body, maxAvatarUploadBytes+1))
		if err != nil || len(raw) > maxAvatarUploadBytes {
			http.Error(w, "Imagem excede o limite de 5 MB.", http.StatusRequestEntityTooLarge)
			return
		}
	}

	if len(raw) == 0 {
		http.Error(w, "Arquivo de imagem vazio.", http.StatusBadRequest)
		return
	}

	detected := http.DetectContentType(raw)
	if detected != "image/png" && detected != "image/jpeg" {
		http.Error(w, "Formato não suportado. Envie uma imagem PNG ou JPEG válida.", http.StatusUnsupportedMediaType)
		return
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		http.Error(w, "Não foi possível decodificar a imagem enviada.", http.StatusBadRequest)
		return
	}
	if cfg.Width > maxAvatarSourceDim || cfg.Height > maxAvatarSourceDim || int64(cfg.Width)*int64(cfg.Height) > maxAvatarSourcePixel {
		http.Error(w, "Dimensões da imagem excedem o limite máximo suportado (4096×4096 px).", http.StatusBadRequest)
		return
	}

	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		http.Error(w, "Não foi possível decodificar a imagem enviada.", http.StatusBadRequest)
		return
	}

	normalized := resizeIfNeeded(img, maxAvatarDimension)
	var outBuf bytes.Buffer
	if err := png.Encode(&outBuf, normalized); err != nil {
		http.Error(w, "Falha ao processar a imagem.", http.StatusInternalServerError)
		return
	}

	dir := a.avatarsDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		http.Error(w, "Falha ao preparar pasta de avatares.", http.StatusInternalServerError)
		return
	}

	var rnd [16]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		http.Error(w, "Falha ao gerar identificador da imagem.", http.StatusInternalServerError)
		return
	}
	filename := hex.EncodeToString(rnd[:]) + ".png"
	dest := filepath.Join(dir, filename)
	if err := os.WriteFile(dest, outBuf.Bytes(), 0600); err != nil {
		http.Error(w, "Falha ao salvar a foto de perfil.", http.StatusInternalServerError)
		return
	}

	prev, updated, err := u.UpdateAvatar(r.Context(), sessionToken(r), filename)
	if err != nil {
		_ = os.Remove(dest)
		http.Error(w, "Não foi possível atualizar a foto de perfil.", http.StatusUnprocessableEntity)
		return
	}
	_ = u.SaveAvatarData(r.Context(), user.ID, outBuf.Bytes())
	if prev != "" && safeAvatarFilePattern.MatchString(prev) && prev != filename {
		_ = os.Remove(filepath.Join(dir, prev))
	}

	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    user.ID,
		ActorName:  user.DisplayName,
		ActorRole:  string(user.Role),
		Action:     "user.avatar_updated",
		EntityType: "user",
		EntityID:   user.ID,
		Summary:    "Foto de perfil atualizada",
		Outcome:    "success",
	}, nil)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(updated)
}

func (a *api) deleteAvatar(w http.ResponseWriter, r *http.Request) {
	u := a.identityRepo()
	user, err := u.Authenticate(r.Context(), sessionToken(r))
	if err != nil {
		http.Error(w, "Confira suas credenciais ou entre novamente.", http.StatusUnauthorized)
		return
	}
	prev, updated, err := u.UpdateAvatar(r.Context(), sessionToken(r), "")
	if err != nil {
		http.Error(w, "Não foi possível remover a foto de perfil.", http.StatusUnprocessableEntity)
		return
	}
	if prev != "" && safeAvatarFilePattern.MatchString(prev) && a.avatarsDir() != "" {
		_ = os.Remove(filepath.Join(a.avatarsDir(), prev))
	}

	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    user.ID,
		ActorName:  user.DisplayName,
		ActorRole:  string(user.Role),
		Action:     "user.avatar_removed",
		EntityType: "user",
		EntityID:   user.ID,
		Summary:    "Foto de perfil removida",
		Outcome:    "success",
	}, nil)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(updated)
}

func (a *api) serveAvatar(w http.ResponseWriter, r *http.Request) {
	u := a.identityRepo()
	if _, err := u.Authenticate(r.Context(), sessionToken(r)); err != nil {
		http.Error(w, "Não autorizado.", http.StatusUnauthorized)
		return
	}
	userID := r.PathValue("id")
	filename, dbData, err := u.UserAvatarData(r.Context(), userID)
	if err != nil || filename == "" || !safeAvatarFilePattern.MatchString(filename) {
		http.NotFound(w, r)
		return
	}
	var data []byte
	if dir := a.avatarsDir(); dir != "" {
		fullPath := filepath.Join(dir, filepath.Base(filename))
		if diskData, readErr := os.ReadFile(fullPath); readErr == nil && len(diskData) > 0 {
			data = diskData
			if len(dbData) == 0 {
				_ = u.SaveAvatarData(r.Context(), userID, diskData)
			}
		} else if len(dbData) > 0 {
			data = dbData
			if os.MkdirAll(dir, 0700) == nil {
				_ = os.WriteFile(fullPath, dbData, 0600)
			}
		}
	} else if len(dbData) > 0 {
		data = dbData
	}
	if len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(data)
}

func resizeIfNeeded(src image.Image, maxDim int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	if w <= maxDim && h <= maxDim {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		return dst
	}
	var nw, nh int
	if w >= h {
		nw = maxDim
		nh = max(1, (h*maxDim)/w)
	} else {
		nh = maxDim
		nw = max(1, (w*maxDim)/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy := b.Min.Y + (y*h)/nh
		for x := 0; x < nw; x++ {
			sx := b.Min.X + (x*w)/nw
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}
