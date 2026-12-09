# ProtocolX laboratory worker image (Profile B — Full Lab).
# Build from the repository root:
#   docker build -f deploy/lab/Dockerfile -t protocolx-lab .
#
# Contains three binaries built from ./backend:
#   protocolx-lab         the worker (HTTP :7070, internal network only)
#   protocolx             the instrumented lab client, run inside netns px-cli
#   protocolx-testserver  the h1/h2/h3 test server, run inside netns px-srv

FROM golang:1.27 AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o /out/protocolx-lab ./cmd/protocolx-lab \
 && go build -trimpath -ldflags="-s -w" -o /out/protocolx ./cmd/protocolx \
 && go build -trimpath -ldflags="-s -w" -o /out/protocolx-testserver ./cmd/protocolx-testserver

FROM debian:trixie-slim
# iproute2: ip, tc, ss, nstat · tcpdump: lab captures · procps: sysctl
# util-linux: unshare, which gives sysctl writes a private, writable /proc
RUN apt-get update \
 && apt-get install -y --no-install-recommends iproute2 tcpdump procps util-linux ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/ /usr/local/bin/
ENV PX_LAB_ADDR=:7070 \
    PX_CLI_BIN=/usr/local/bin/protocolx \
    PX_TESTSERVER_BIN=/usr/local/bin/protocolx-testserver \
    PX_LAB_CERT_DIR=/data/lab-ca \
    PX_LAB_DATA_DIR=/data/lab
VOLUME ["/data"]
EXPOSE 7070
# Why root: creating network namespaces (`ip netns add` bind-mounts under
# /run/netns), moving veths between namespaces and attaching qdiscs require
# CAP_SYS_ADMIN + CAP_NET_ADMIN, and tcpdump requires CAP_NET_RAW. These
# capabilities only apply to root inside the container, so the worker runs as
# container-root with ONLY those three capabilities added (cap_drop: ALL in
# compose), no --privileged, no host network, and no Docker socket.
HEALTHCHECK --interval=30s --timeout=3s CMD ["/usr/local/bin/protocolx-lab", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/protocolx-lab"]
