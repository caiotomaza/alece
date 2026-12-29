#!/usr/bin/env bash
# Ensaio exclusivo de runner descartável. Uso: bash packaging/docker/test.sh [versão]
# O ensaio usa um volume anônimo temporário. Requer Docker e Python 3.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && "${RUNNER_ENVIRONMENT:-}" == github-hosted ]] || exit 2
version=${1:-dev}
[[ "$version" =~ ^(dev|[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.-]+)?)$ ]] || exit 2
image="alece-local:$version"
docker build --platform linux/amd64 --build-arg VERSION="$version" -t "$image" -f docker/Dockerfile .
python3 -B tools/test_nas.py "$image"
