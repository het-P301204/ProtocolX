# ProtocolX API image (all profiles).
# Build from the repository root:
#   docker build -f deploy/api/Dockerfile -t protocolx-api .
#
# Static Go binaries on a distroless, non-root base. No shell, no package
# manager, no extra capabilities. The prerecorded samples are baked in for the
# Restricted Demo profile and the "demo data" setting.

FROM golang:1.27 AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o /out/protocolx-api ./cmd/protocolx-api \
 && go build -trimpath -ldflags="-s -w" -o /out/protocolx ./cmd/protocolx \
 && mkdir -p /out/data/certs

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/protocolx-api /out/protocolx /usr/local/bin/
COPY --from=build --chown=65532:65532 /out/data /data
COPY samples/ /samples/
ENV PX_API_ADDR=:8080 \
    PX_CERT_DIR=/data/certs \
    PX_SAMPLES_DIR=/samples
USER 65532:65532
EXPOSE 8080/tcp 4433/udp
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=4s --start-period=10s CMD ["/usr/local/bin/protocolx-api", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/protocolx-api"]
