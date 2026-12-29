#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BUILD_DIR="$ROOT/build"
VERSION="${VERSION:-v1.0.0d}"
[[ "$VERSION" =~ ^(dev|v?[0-9]+\.[0-9]+\.[0-9]+[a-zA-Z0-9.-]*)$ ]] || exit 2
[[ "$VERSION" == dev || "$VERSION" == v* ]] || VERSION="v$VERSION"
[[ "$(uname -m)" == x86_64 ]] || exit 2
WORK="$(mktemp -d)"
APPDIR="$WORK/alece.AppDir"
OUTPUT="$BUILD_DIR/alece-$VERSION.AppImage"

cleanup() {
  rm -rf "$WORK"
}
trap cleanup EXIT

alece_stamp() {
  date '+%d/%m/%Y %H:%M'
}

run_step() {
  local label="$1"
  shift
  local stamp log pid frames i ch
  stamp="$(alece_stamp)"
  log="$(mktemp)"
  frames='|/-\'
  i=0

  "$@" >"$log" 2>&1 &
  pid=$!

  if [[ -t 1 ]]; then
    while kill -0 "$pid" 2>/dev/null; do
      ch="${frames:$((i % 4)):1}"
      printf '\r%s  ALECE: %s... %s ' "$stamp" "$label" "$ch"
      i=$((i + 1))
      sleep 0.12
    done
  else
    printf '%s  ALECE: %s...\n' "$stamp" "$label"
  fi

  if wait "$pid"; then
    if [[ -t 1 ]]; then
      printf '\r%s  ALECE: %s \033[32m[OK]\033[0m   \n' "$stamp" "$label"
    else
      printf '%s  ALECE: %s [OK]\n' "$stamp" "$label"
    fi
    rm -f "$log"
  else
    local code=$?
    if [[ -t 1 ]]; then
      printf '\r%s  ALECE: %s \033[31m[ERRO]\033[0m \n' "$stamp" "$label"
    else
      printf '%s  ALECE: %s [ERRO]\n' "$stamp" "$label"
    fi
    cat "$log" >&2
    rm -f "$log"
    exit "$code"
  fi
}

mkdir -p \
  "$BUILD_DIR" \
  "$APPDIR/usr/bin" \
  "$APPDIR/usr/share/applications" \
  "$APPDIR/usr/share/metainfo" \
  "$APPDIR/usr/share/icons/hicolor/scalable/apps" \
  "$APPDIR/usr/share/icons/hicolor/256x256/apps"

if [[ "${SKIP_FRONTEND_BUILD:-0}" != "1" ]]; then
  run_step "Compilando interface Vue 3" npm --prefix "$ROOT/web" run build
else
  printf '%s  ALECE: Usando interface Vue 3 já compilada [OK]\n' "$(alece_stamp)"
fi

if [[ -n "${LINUX_BIN:-}" ]]; then
  cp "$LINUX_BIN" "$APPDIR/usr/bin/alece"
  chmod +x "$APPDIR/usr/bin/alece"
  printf '%s  ALECE: Usando binário Linux informado [OK]\n' "$(alece_stamp)"
else
  run_step "Compilando binário Linux ($VERSION)" env GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
    go build -C "$ROOT" -trimpath -ldflags="-s -w -X alece/internal/updater.CurrentVersion=$VERSION" -o "$APPDIR/usr/bin/alece" ./cmd/server
fi

run_step "Empacotando importador Python" bash -c "cd \"$ROOT\" && python3 tools/build_importer.py \"$APPDIR/usr/bin\""
run_step "Gerando avisos e licenças de terceiros" bash -c "cd \"$ROOT\" && python3 tools/notices.py \"$APPDIR\" && cp LICENSE docs/assets/{inter,lucide}-license.txt \"$APPDIR/\""

cp "$ROOT/docs/assets/alece.svg" "$APPDIR/alece.svg"
cp "$ROOT/docs/assets/alece.svg" "$APPDIR/usr/share/icons/hicolor/scalable/apps/alece.svg"
if [[ -f "$ROOT/docs/assets/alece.png" ]]; then
  cp "$ROOT/docs/assets/alece.png" "$APPDIR/alece.png"
  cp "$ROOT/docs/assets/alece.png" "$APPDIR/.DirIcon"
  cp "$ROOT/docs/assets/alece.png" "$APPDIR/usr/share/icons/hicolor/256x256/apps/alece.png"
fi

cat > "$APPDIR/alece.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=alece
GenericName=Finanças Pessoais
Comment=Finanças pessoais e familiares, com os dados na sua máquina
Exec=alece
Icon=alece
Terminal=false
Categories=Office;Finance;
StartupWMClass=alece
X-AppImage-Name=alece
EOF
cp "$APPDIR/alece.desktop" "$APPDIR/usr/share/applications/alece.desktop"

cat > "$APPDIR/usr/share/metainfo/io.github.caiotomaza.alece.appdata.xml" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<component type="desktop-application">
  <id>io.github.caiotomaza.alece</id>
  <metadata_license>MIT</metadata_license>
  <project_license>GPL-3.0-only</project_license>
  <name>alece</name>
  <summary>Finanças pessoais e familiares, com os dados na sua máquina</summary>
  <description>
    <p>O ALECE reúne saldo das contas, despesas, faturas, investimentos e objetivos financeiros em execução 100% local.</p>
  </description>
  <url type="homepage">https://github.com/caiotomaza/alece</url>
  <launchable type="desktop-id">alece.desktop</launchable>
</component>
EOF

cat > "$APPDIR/AppRun" <<'EOF'
#!/bin/sh
HERE="$(dirname "$(readlink -f "$0")")"
export ALECE_MODE="linux-appimage"
export ALECE_IMPORTER="$HERE/usr/bin/alece-importador/alece-importador"
exec "$HERE/usr/bin/alece" "$@"
EOF
chmod +x "$APPDIR/AppRun"

APPIMAGETOOL="${APPIMAGETOOL:-appimagetool}"
command -v "$APPIMAGETOOL" >/dev/null || { echo "Instale appimagetool ou defina APPIMAGETOOL" >&2; exit 1; }
if [[ "$APPIMAGETOOL" == *.AppImage ]]; then
  run_step "Gerando pacote AppImage ($VERSION)" env ARCH=x86_64 "$APPIMAGETOOL" --appimage-extract-and-run "$APPDIR" "$OUTPUT"
else
  run_step "Gerando pacote AppImage ($VERSION)" env ARCH=x86_64 "$APPIMAGETOOL" "$APPDIR" "$OUTPUT"
fi

run_step "Executando teste de fumaça do AppImage" bash -c "cd \"$WORK\" && \"$OUTPUT\" --appimage-extract > /dev/null && python3 \"$ROOT/tools/smoke_package.py\" \"$WORK/squashfs-root/AppRun\""

HASH="$(sha256sum "$OUTPUT" | awk '{print $1}')"
printf '\n%s  ALECE: Build concluída com sucesso\n' "$(alece_stamp)"
printf '  Arquivo : %s\n' "$OUTPUT"
printf '  SHA-256 : %s\n' "$HASH"
