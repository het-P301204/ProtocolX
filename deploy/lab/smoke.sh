#!/usr/bin/env bash
# Full Lab smoke test on a real Linux kernel (used by CI; also runnable on a
# Linux host with Docker). It builds the lab worker image, starts it with the
# same restricted capabilities as docker-compose.yml, and runs one short
# network experiment and one handshake capture through netns + netem.
#
# The worker port is published on 127.0.0.1 ONLY for this test.
set -euo pipefail
cd "$(dirname "$0")/../.."

IMAGE=protocolx-lab:smoke
NAME=protocolx-lab-smoke
TOKEN=$(openssl rand -hex 16)
APPARMOR=()
if [ "${PX_SMOKE_APPARMOR_UNCONFINED:-0}" = "1" ]; then
  APPARMOR=(--security-opt apparmor=unconfined)
fi

docker build -f deploy/lab/Dockerfile -t "$IMAGE" .
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" \
  --cap-drop ALL --cap-add NET_ADMIN --cap-add NET_RAW --cap-add SYS_ADMIN \
  --security-opt no-new-privileges:true "${APPARMOR[@]}" \
  -e PX_LAB_TOKEN="$TOKEN" -p 127.0.0.1:7070:7070 "$IMAGE"
trap 'docker logs "$NAME" | tail -50; docker rm -f "$NAME" >/dev/null' EXIT

for _ in $(seq 1 30); do
  curl -fsS http://127.0.0.1:7070/health >/dev/null 2>&1 && break
  sleep 1
done

echo "== capabilities"
curl -fsS -H "X-PX-Lab-Token: $TOKEN" http://127.0.0.1:7070/capabilities | tee /tmp/px-caps.json
echo

run() { # kind params-json
  curl -sS -N -H "X-PX-Lab-Token: $TOKEN" -H 'Content-Type: application/json' \
    -d "{\"kind\":\"$1\",\"params\":$2}" http://127.0.0.1:7070/run
}

echo "== netsim (mobile-4g profile, h2 and h3)"
for proto in h2 h3; do
  run netsim "{\"protocol\":\"$proto\",\"profileId\":\"mobile-4g\",\"workload\":{\"requests\":10,\"concurrency\":1,\"payloadBytes\":16384,\"warmup\":1,\"durationSec\":60}}" > "/tmp/px-netsim-$proto.ndjson"
  tail -1 "/tmp/px-netsim-$proto.ndjson" | head -c 1500; echo
  tail -1 "/tmp/px-netsim-$proto.ndjson" | grep -q '"type":"result"' || { echo "netsim $proto produced no result"; exit 1; }
  tail -1 "/tmp/px-netsim-$proto.ndjson" | grep -q '"verified":true' || { echo "netsim $proto: applied netem configuration was not verified"; exit 1; }
done

echo "== handshake capture (h3 through the lab)"
run handshake '{"mode":"h3","capture":true}' > /tmp/px-hs.ndjson
tail -1 /tmp/px-hs.ndjson | head -c 800; echo
tail -1 /tmp/px-hs.ndjson | grep -q '"type":"result"' || { echo "handshake produced no result"; exit 1; }

echo "lab smoke test passed"
