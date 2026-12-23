# syntax=docker/dockerfile:1
# Build dari root repo: docker build -f api/Dockerfile .
# Model pengenal wajah dan detektor wajah di models/ ikut masuk image, jadi image bisa jalan tanpa volume.

# Versi onnxruntime harus cocok dengan header C di github.com/yalue/onnxruntime_go (lihat go.mod).
ARG ORT_VERSION=1.31.0

FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api/ .
ARG VERSION=dev
RUN CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/buntuface-api ./cmd/server

FROM golang:1.26-bookworm AS ort
ARG ORT_VERSION
ARG TARGETARCH
RUN set -eux; \
    case "${TARGETARCH:-amd64}" in \
      amd64) arch=x64 ;; \
      arm64) arch=aarch64 ;; \
      *) echo "arsitektur tidak didukung: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    curl -fsSL -o /tmp/ort.tgz "https://github.com/microsoft/onnxruntime/releases/download/v${ORT_VERSION}/onnxruntime-linux-${arch}-${ORT_VERSION}.tgz"; \
    mkdir -p /ort && tar -xzf /tmp/ort.tgz -C /ort --strip-components=1

FROM debian:bookworm-slim
RUN useradd --system --uid 10001 --no-create-home buntuface
COPY --from=ort /ort/lib/libonnxruntime.so* /usr/local/lib/
RUN ldconfig
COPY --from=build /out/buntuface-api /usr/local/bin/buntuface-api
COPY models/buntuface.onnx models/face_detection_yunet_2023mar.onnx /models/
ENV ORT_LIB_PATH=/usr/local/lib/libonnxruntime.so \
    MODEL_PATH=/models/buntuface.onnx \
    ADDR=:8000
USER buntuface
EXPOSE 8000
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=3 \
  CMD ["/usr/local/bin/buntuface-api", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/buntuface-api"]
