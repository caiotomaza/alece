#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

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

for cmd in go node npm python3; do
  if command -v "$cmd" >/dev/null 2>&1; then
    printf '%s  ALECE: %s disponível [OK]\n' "$(alece_stamp)" "$cmd"
  else
    printf '%s  ALECE: %s não encontrado no PATH. Instale Go, Node.js e Python 3.12+ antes de continuar.\n' "$(alece_stamp)" "$cmd" >&2
    exit 1
  fi
done

if [[ ! -d "$ROOT/.venv" ]]; then
  run_step "Criando ambiente virtual Python (.venv)" python3 -m venv "$ROOT/.venv"
else
  printf '%s  ALECE: Ambiente virtual Python (.venv) já existe [OK]\n' "$(alece_stamp)"
fi

run_step "Instalando dependências Python do importador" "$ROOT/.venv/bin/python" -m pip install --upgrade pip openpyxl==3.1.5 pdfplumber==0.11.11 pyinstaller==6.22.3
run_step "Instalando dependências do frontend (web/)" npm --prefix "$ROOT/web" ci
run_step "Baixando módulos Go do projeto" go mod download -C "$ROOT"

printf '\n%s  ALECE: Ambiente Linux pronto para build e desenvolvimento\n' "$(alece_stamp)"
printf '  Para gerar o AppImage:\n'
printf '  bash packaging/linux/build.sh\n'
