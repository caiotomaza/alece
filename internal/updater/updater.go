package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNoPublishedRelease = errors.New("nenhuma release publicada encontrada no GitHub")
	configMu              sync.Mutex
)

var CurrentVersion = "dev"

const (
	GitHubRepo         = "caiotomaza/alece"
	DefaultDockerImage = "caiotomaz/alece:latest"
)

// RuntimeMode identifies how the ALECE instance is packaged and deployed.
type RuntimeMode string

const (
	ModeWindowsDesktop RuntimeMode = "windows-desktop"
	ModeLinuxAppImage  RuntimeMode = "linux-appimage"
	ModeDockerNAS      RuntimeMode = "docker-nas"
)

// DetectRuntimeMode infers the active deployment scenario from environment
// variables, container markers, and host OS.
func DetectRuntimeMode() RuntimeMode {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ALECE_MODE"))) {
	case "nas", "docker", "docker-nas", "container":
		return ModeDockerNAS
	case "linux-appimage", "appimage", "linux":
		return ModeLinuxAppImage
	case "windows-desktop", "windows":
		return ModeWindowsDesktop
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return ModeDockerNAS
	}
	if os.Getenv("APPIMAGE") != "" {
		return ModeLinuxAppImage
	}
	if runtime.GOOS == "windows" {
		return ModeWindowsDesktop
	}
	if runtime.GOOS == "linux" {
		return ModeLinuxAppImage
	}
	return ModeWindowsDesktop
}

// SupportsAutoUpdate reports whether this runtime mode performs silent
// background binary updates (only Windows desktop). Linux AppImage gives
// visual user control via GearLever/AppImage managers, and Docker NAS updates
// via Docker Hub image pulls.
func (m RuntimeMode) SupportsAutoUpdate() bool {
	return m == ModeWindowsDesktop
}

// DockerImage returns the configured container image reference for NAS deployments.
func DockerImage() string {
	if v := strings.TrimSpace(os.Getenv("ALECE_DOCKER_IMAGE")); v != "" {
		return v
	}
	return DefaultDockerImage
}

func releaseAPIURL() string {
	u := url.URL{
		Scheme: "https",
		Host:   "api.github.com",
		Path:   "/repos/" + GitHubRepo + "/releases/latest",
	}
	return u.String()
}

func releasesPageURL() string {
	u := url.URL{
		Scheme: "https",
		Host:   "github.com",
		Path:   "/" + GitHubRepo + "/releases",
	}
	return u.String()
}

// Config persists user update preferences and last check metadata.
type Config struct {
	AutoUpdate    bool   `json:"auto_update"`
	LastCheckedAt string `json:"last_checked_at"`
	LatestVersion string `json:"latest_version"`
	LatestURL     string `json:"latest_url"`
	AssetName     string `json:"asset_name"`
	AssetURL      string `json:"asset_url"`
}

// State tracks an in-progress or recently finished update operation.
type State struct {
	Status        string `json:"status"` // "idle" | "checking" | "updating" | "updated" | "error"
	Percent       int    `json:"percent"`
	TargetVersion string `json:"target_version"`
	Message       string `json:"message"`
	UpdatedAt     string `json:"updated_at"`
}

// PreFlightSummary summarizes the silent pre-startup/pre-update health check.
type PreFlightSummary struct {
	OK              bool     `json:"ok"`
	DBIntegrity     string   `json:"db_integrity"`
	StorageWritable bool     `json:"storage_writable"`
	BackupCount     int      `json:"backup_count"`
	CheckedAt       string   `json:"checked_at"`
	Issues          []string `json:"issues,omitempty"`
}

// Status is the API payload returned to the Updates settings view.
type Status struct {
	CurrentVersion     string            `json:"current_version"`
	RuntimeMode        RuntimeMode       `json:"runtime_mode"`
	SupportsAutoUpdate bool              `json:"supports_auto_update"`
	DockerImage        string            `json:"docker_image,omitempty"`
	AutoUpdate         bool              `json:"auto_update"`
	LastCheckedAt      string            `json:"last_checked_at"`
	LatestVersion      string            `json:"latest_version"`
	LatestURL          string            `json:"latest_url"`
	AssetName          string            `json:"asset_name"`
	AssetURL           string            `json:"asset_url"`
	UpdateAvailable    bool              `json:"update_available"`
	State              State             `json:"state"`
	PreFlight          *PreFlightSummary `json:"preflight,omitempty"`
}

func configPath(rootDir string) string {
	return filepath.Join(rootDir, "config", "update.json")
}

func statePath(rootDir string) string {
	return filepath.Join(rootDir, "config", "update_state.json")
}

func versionFilePath(rootDir string) string {
	return filepath.Join(rootDir, "config", "version.txt")
}

func WriteInstalledVersion(rootDir, version string) {
	if rootDir == "" || version == "" {
		return
	}
	_ = os.MkdirAll(filepath.Join(rootDir, "config"), 0700)
	_ = os.WriteFile(versionFilePath(rootDir), []byte(strings.TrimSpace(version)), 0644)
}

func ReadInstalledVersion(rootDir string) string {
	b, err := os.ReadFile(versionFilePath(rootDir))
	if err != nil {
		return CurrentVersion
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return CurrentVersion
	}
	return v
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".alece-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func isAllowedGitHubHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "github.com" || h == "api.github.com" || h == "objects.githubusercontent.com" || h == "release-assets.githubusercontent.com"
}

func safeGitHubHTTPSURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.User != nil {
		return ""
	}
	if !isAllowedGitHubHost(u.Hostname()) {
		return ""
	}
	return u.String()
}

func LoadConfig(rootDir string) Config {
	configMu.Lock()
	defer configMu.Unlock()
	return loadConfigLocked(rootDir)
}

func loadConfigLocked(rootDir string) Config {
	cfg := Config{AutoUpdate: false}
	if rootDir == "" {
		return cfg
	}
	b, err := os.ReadFile(configPath(rootDir))
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(b, &cfg)
	return cfg
}

func SaveConfig(rootDir string, cfg Config) error {
	configMu.Lock()
	defer configMu.Unlock()
	return saveConfigLocked(rootDir, cfg)
}

func saveConfigLocked(rootDir string, cfg Config) error {
	if rootDir == "" {
		return nil
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(configPath(rootDir), b, 0600)
}

// SetAutoUpdate atomically updates only the AutoUpdate flag in update.json.
func SetAutoUpdate(rootDir string, enabled bool) error {
	configMu.Lock()
	defer configMu.Unlock()
	cfg := loadConfigLocked(rootDir)
	cfg.AutoUpdate = enabled
	return saveConfigLocked(rootDir, cfg)
}

func LoadState(rootDir string) State {
	configMu.Lock()
	defer configMu.Unlock()
	st := State{Status: "idle"}
	if rootDir == "" {
		return st
	}
	b, err := os.ReadFile(statePath(rootDir))
	if err != nil {
		return st
	}
	_ = json.Unmarshal(b, &st)
	if st.Status == "" {
		st.Status = "idle"
	}
	return st
}

func SaveState(rootDir string, st State) error {
	configMu.Lock()
	defer configMu.Unlock()
	if rootDir == "" {
		return nil
	}
	st.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(statePath(rootDir), b, 0600)
}

// IsInProgress returns true if an update is currently marked as running
// and its timestamp is fresh (< 10 minutes old to avoid stale lockouts after crashes).
func IsInProgress(rootDir string) (bool, State) {
	st := LoadState(rootDir)
	if st.Status != "updating" {
		return false, st
	}
	t, err := time.Parse(time.RFC3339, st.UpdatedAt)
	if err != nil || time.Since(t) > 10*time.Minute {
		return false, st
	}
	return true, st
}

func ShouldCheckToday(cfg Config, now time.Time) bool {
	if !cfg.AutoUpdate {
		return false
	}
	if cfg.LastCheckedAt == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, cfg.LastCheckedAt)
	if err != nil {
		return true
	}
	return now.Sub(t) >= 24*time.Hour
}

// CompareVersions returns 1 if latest > current, -1 if latest < current, 0 if equal.
// Supports local development builds with a trailing 'd' suffix (e.g. v1.0.0d < v1.0.0).
func CompareVersions(current, latest string) int {
	parse := func(v string) ([3]int, bool) {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		v = strings.TrimPrefix(v, "V")
		if idx := strings.IndexAny(v, "-+"); idx >= 0 {
			v = v[:idx]
		}
		isDev := false
		if strings.HasSuffix(strings.ToLower(v), "d") {
			isDev = true
			v = v[:len(v)-1]
		}
		parts := strings.Split(v, ".")
		var out [3]int
		for i := 0; i < len(parts) && i < 3; i++ {
			seg := parts[i]
			end := 0
			for end < len(seg) && seg[end] >= '0' && seg[end] <= '9' {
				end++
			}
			if end > 0 {
				n, _ := strconv.Atoi(seg[:end])
				out[i] = n
			}
		}
		return out, isDev
	}
	c, cDev := parse(current)
	l, lDev := parse(latest)
	for i := 0; i < 3; i++ {
		if l[i] > c[i] {
			return 1
		}
		if l[i] < c[i] {
			return -1
		}
	}
	if cDev && !lDev {
		return 1
	}
	if !cDev && lDev {
		return -1
	}
	return 0
}

// ReleaseAsset represents a downloadable artifact attached to a GitHub release.
type ReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// SelectReleaseAsset picks the official distribution asset matching the active
// runtime mode (Windows .exe installer, Linux .AppImage, or none for Docker NAS).
func SelectReleaseAsset(mode RuntimeMode, assets []ReleaseAsset) (name, downloadURL string) {
	switch mode {
	case ModeLinuxAppImage:
		for _, a := range assets {
			low := strings.ToLower(a.Name)
			if strings.Contains(low, "alece") && strings.HasSuffix(low, ".appimage") {
				return a.Name, a.BrowserDownloadURL
			}
		}
		for _, a := range assets {
			if strings.HasSuffix(strings.ToLower(a.Name), ".appimage") {
				return a.Name, a.BrowserDownloadURL
			}
		}
		return "", ""
	case ModeDockerNAS:
		return "", ""
	default:
		for _, a := range assets {
			low := strings.ToLower(a.Name)
			if (strings.Contains(low, "windows") || strings.Contains(low, "setup")) && strings.HasSuffix(low, ".exe") {
				return a.Name, a.BrowserDownloadURL
			}
		}
		for _, a := range assets {
			if strings.HasSuffix(strings.ToLower(a.Name), ".exe") {
				return a.Name, a.BrowserDownloadURL
			}
		}
		return "", ""
	}
}

func BuildStatus(rootDir string) Status {
	mode := DetectRuntimeMode()
	cur := ReadInstalledVersion(rootDir)
	cfg := LoadConfig(rootDir)
	st := LoadState(rootDir)
	avail := cfg.LatestVersion != "" && CompareVersions(cur, cfg.LatestVersion) > 0

	out := Status{
		CurrentVersion:     cur,
		RuntimeMode:        mode,
		SupportsAutoUpdate: mode.SupportsAutoUpdate(),
		AutoUpdate:         cfg.AutoUpdate && mode.SupportsAutoUpdate(),
		LastCheckedAt:      cfg.LastCheckedAt,
		LatestVersion:      cfg.LatestVersion,
		LatestURL:          safeGitHubHTTPSURL(cfg.LatestURL),
		AssetName:          cfg.AssetName,
		AssetURL:           safeGitHubHTTPSURL(cfg.AssetURL),
		UpdateAvailable:    avail,
		State:              st,
	}
	if mode == ModeDockerNAS {
		out.DockerImage = DockerImage()
	}
	return out
}

type githubRelease struct {
	TagName string         `json:"tag_name"`
	HTMLURL string         `json:"html_url"`
	Assets  []ReleaseAsset `json:"assets"`
}

func CheckLatestRelease(ctx context.Context, rootDir string) (Status, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseAPIURL(), nil)
	if err != nil {
		return BuildStatus(rootDir), err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "alece-updater/"+ReadInstalledVersion(rootDir))

	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(nextReq *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("redirecionamentos excessivos")
			}
			if !strings.EqualFold(nextReq.URL.Scheme, "https") || !isAllowedGitHubHost(nextReq.URL.Hostname()) {
				return errors.New("redirecionamento bloqueado")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return BuildStatus(rootDir), fmt.Errorf("não foi possível consultar o GitHub: %w", err)
	}
	defer resp.Body.Close()

	checkedAt := time.Now().UTC().Format(time.RFC3339)

	if resp.StatusCode == http.StatusNotFound {
		configMu.Lock()
		cfg := loadConfigLocked(rootDir)
		cfg.LastCheckedAt = checkedAt
		cfg.LatestVersion = ""
		cfg.LatestURL = releasesPageURL()
		cfg.AssetName = ""
		cfg.AssetURL = ""
		_ = saveConfigLocked(rootDir, cfg)
		configMu.Unlock()
		_ = SaveState(rootDir, State{Status: "error", Message: ErrNoPublishedRelease.Error()})
		return BuildStatus(rootDir), ErrNoPublishedRelease
	}
	if resp.StatusCode != http.StatusOK {
		configMu.Lock()
		cfg := loadConfigLocked(rootDir)
		cfg.LastCheckedAt = checkedAt
		cfg.LatestVersion = ""
		_ = saveConfigLocked(rootDir, cfg)
		configMu.Unlock()
		err := fmt.Errorf("falha ao verificar releases no GitHub (status %d)", resp.StatusCode)
		_ = SaveState(rootDir, State{Status: "error", Message: err.Error()})
		return BuildStatus(rootDir), err
	}

	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return BuildStatus(rootDir), fmt.Errorf("resposta inválida do GitHub: %w", err)
	}

	mode := DetectRuntimeMode()
	assetName, assetURL := SelectReleaseAsset(mode, rel.Assets)
	configMu.Lock()
	cfg := loadConfigLocked(rootDir)
	cfg.LastCheckedAt = checkedAt
	cfg.LatestVersion = strings.TrimSpace(rel.TagName)
	cfg.LatestURL = safeGitHubHTTPSURL(rel.HTMLURL)
	if cfg.LatestURL == "" {
		cfg.LatestURL = releasesPageURL()
	}
	cfg.AssetName = assetName
	cfg.AssetURL = safeGitHubHTTPSURL(assetURL)
	_ = saveConfigLocked(rootDir, cfg)
	configMu.Unlock()
	_ = SaveState(rootDir, State{Status: "idle"})
	return BuildStatus(rootDir), nil
}
