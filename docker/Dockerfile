# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:26-bookworm-slim AS frontend
WORKDIR /src
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS backend
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=dev
RUN test "$TARGETARCH" = amd64 && test "$TARGETOS" = linux
WORKDIR /src
COPY go.* ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=frontend /src/dist web/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -X alece/internal/updater.CurrentVersion=${VERSION}" -o /alece ./cmd/server

FROM python:3.14-slim
LABEL org.opencontainers.image.title="ALECE" \
      org.opencontainers.image.description="Finanças pessoais e familiares, self-hosted para NAS (AMD64)" \
      org.opencontainers.image.url="https://github.com/caiotomaza/alece" \
      org.opencontainers.image.source="https://github.com/caiotomaza/alece" \
      org.opencontainers.image.licenses="GPL-3.0-only"

RUN pip install --no-cache-dir openpyxl==3.1.5 pdfplumber==0.11.11 \
    && mkdir -p /data /opt/alece \
    && chown -R 10001:10001 /data

RUN --mount=from=backend,source=/go/pkg/mod,target=/go/pkg/mod \
    --mount=from=backend,source=/usr/local/go,target=/usr/local/go \
    --mount=from=frontend,source=/src,target=/work/web \
    --mount=type=bind,target=/context \
    cd /work && ln -s /context/docs docs && ln -s /context/go.mod go.mod && \
    python /context/tools/notices.py --container /opt/alece && unlink docs && unlink go.mod
COPY --from=backend /alece /usr/local/bin/alece
COPY LICENSE docs/assets/inter-license.txt docs/assets/lucide-license.txt /opt/alece/
COPY tools/importador/src/ /opt/alece/
COPY tools/importador/launcher.py /opt/alece/launcher.py
RUN printf '#!/bin/sh\nexec python /opt/alece/launcher.py "$@"\n' > /usr/local/bin/importador \
    && chmod 755 /usr/local/bin/importador /usr/local/bin/alece

ENV ALECE_MODE=nas \
    ALECE_DOCKER_IMAGE=caiotomaz/alece:latest \
    ALECE_IMPORTER=/usr/local/bin/importador \
    ALECE_ADDR=0.0.0.0:8080 \
    ALECE_DATA_DIR=/data \
    PYTHONDONTWRITEBYTECODE=1 \
    TZ=America/Sao_Paulo

USER 10001:10001
VOLUME ["/data"]
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD python -c "import http.client; c=http.client.HTTPConnection('127.0.0.1', 8080, timeout=3); c.request('GET', '/healthz'); r=c.getresponse(); assert r.status == 200"

ENTRYPOINT ["alece"]
