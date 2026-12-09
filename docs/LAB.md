# ProtocolX network laboratory

The Full Lab profile (Profile B) adds `protocolx-lab`, a small worker that builds an isolated network out of Linux network namespaces, impairs it with `tc netem`, and runs real HTTP/1.1, HTTP/2 and HTTP/3 traffic through it. Every number it reports was measured. When the host can't do something, the worker says so; it never fills the gap with an estimate.

## Topology

```
 px-cli                          px-rtr (impairment layer)                    px-srv
 ┌──────────────┐  veth  ┌─────────────────────────────────────┐  veth  ┌──────────────────────┐
 │ px-c         │────────│ px-r-c            px-r-s            │────────│ px-s                 │
 │ 10.77.1.2    │        │ 10.77.1.1         10.77.2.1         │        │ 10.77.2.2:8443       │
 │ protocolx    │        │ netem egress =    netem egress =    │        │ protocolx-testserver │
 │ (lab client) │        │ DOWNLINK          UPLINK            │        │ TCP h1/h2 + UDP h3   │
 │ px-c2 ───────│────────│ px-r-c2 (path B, migration lab)     │        └──────────────────────┘
 │ 10.77.3.2    │        │ 10.77.3.1                           │
 └──────────────┘        └─────────────────────────────────────┘
```

* Every veth is created directly inside a lab namespace (`ip -n NS link add … peer … netns NS2`). The host's root namespace, its interfaces, routes and qdiscs are never touched.
* IP forwarding is enabled inside `px-rtr` only.
* netem only shapes **egress**, so the router applies it on both of its veths. The client-facing veth carries the downlink (server → client, `rateKbitDown`) and the server-facing veth carries the uplink (`rateKbitUp`).
* **Latency semantics:** `delayMs` is a **one-way** delay applied in each direction. The round-trip target is `2 × delayMs` and the API reports it as `rttTargetMs`. Loss, duplication and reordering also apply per direction, per packet.

## Experiment workflow (netsim)

The worker streams one NDJSON `log` event per step, tagged with `step`:

1. Protocol selected. 2. Network profile selected. 3. Workload configured. 4. Lab availability checked and the lab CA ensured. 5. Namespaces created and the test server started in `px-srv`. 6. netem applied. 7. The kernel's applied configuration read back (`tc -j qdisc show`) and compared with the request. 8. Warm-up requests run (excluded from results). 9. Measured requests run by `protocolx bench --jsonl` inside `px-cli`. 10. Client telemetry collected. 11. qdisc counters (`tc -s -j`) and kernel TCP retransmission counters (`nstat`) collected. 12. Results calculated. 13. Namespaces, veths and qdiscs removed. 14. Summary emitted as the final `result` event.

The result keeps **configured** values (`configured`, `rttTargetMs`, `applied.verified`, `applied.qdisc`) separate from **observed** ones (`observed.*`). Observed fields that can't be measured for a protocol are `null`, never zero. Two examples: kernel TCP retransmission counters say nothing about QUIC, and RTT from TCP connect time doesn't exist for HTTP/3.

## Running the lab

### Native Linux (recommended)

Requirements: Linux ≥ 5.4, iproute2, tcpdump, and the `sch_netem` kernel module (`modprobe sch_netem`). BBR comparisons also need `modprobe tcp_bbr`.

```bash
docker compose --profile lab up -d --build
```

The compose service for the worker must use:

```yaml
cap_drop: [ALL]
cap_add: [NET_ADMIN, NET_RAW, SYS_ADMIN]
security_opt: ["no-new-privileges:true"]
# no `privileged`, no `network_mode: host`, no /var/run/docker.sock
```

The worker listens on `:7070` on the internal compose network only. Never publish this port. Set `PX_LAB_TOKEN` on both the API and the worker so that only the API can start runs.

Without Docker (development):

```bash
cd backend && go build -o /tmp/px/ ./cmd/protocolx ./cmd/protocolx-testserver ./cmd/protocolx-lab
sudo PX_CLI_BIN=/tmp/px/protocolx PX_TESTSERVER_BIN=/tmp/px/protocolx-testserver \
     PX_LAB_CERT_DIR=/var/lib/protocolx/lab-ca PX_LAB_DATA_DIR=/var/lib/protocolx/lab /tmp/px/protocolx-lab
```

### macOS

macOS has no network namespaces or netem. Run a Linux VM and use the native Linux steps inside it:

* **Lima / Colima:** `limactl start template://docker`, then run compose inside the VM.
* **Multipass:** `multipass launch --name pxlab 24.04`, install Docker, clone the repo.
* **UTM:** any Ubuntu/Debian server VM.

Docker Desktop for Mac runs containers inside its own LinuxKit VM. Namespaces work there. Whether `sch_netem` is available depends on that VM's kernel, so check the Capability Centre rather than assuming it.

### Windows

* **WSL2 + Docker Desktop:** namespaces work. The stock WSL2 kernel has shipped `sch_netem` in recent versions but not in all of them. If the Capability Centre shows `netem: unavailable`, run `wsl --update` or use a custom WSL kernel with `CONFIG_NET_SCH_NETEM=m`. You can also fall back to a Hyper-V VM.
* **Hyper-V VM** with Ubuntu Server: follow the native Linux steps.

## Capability detection

`GET /capabilities` runs real, reversible probes inside a throw-away `px-probe` namespace:

| id | Check performed |
|---|---|
| `lab_worker` | Worker is running, and on which OS |
| `netns` | `ip netns add/del px-probe` |
| `netem` | Adds a 1 ms netem qdisc to `lo` inside `px-probe` |
| `pcap` | tcpdump is present and `CAP_NET_RAW` is in the effective set |
| `udp` | UDP datagram round trip on loopback |
| `tcp_cc` | Lists `net.ipv4.tcp_available_congestion_control` |
| `lab_binaries` | `PX_CLI_BIN` and `PX_TESTSERVER_BIN` exist and are executable |

Probes never run while a lab run is in progress; the cached result is returned instead. On non-Linux hosts every kernel feature is reported `unavailable`, with the requirement.

## Safety model

* **Typed, range-checked requests** (`internal/lab/spec`): every field has a bound, for example delay ≤ 2000 ms, loss ≤ 30 %, requests ≤ 2000, concurrency ≤ 64, duration ≤ 300 s. Unknown JSON fields are rejected.
* **No shell, ever:** commands are argv slices. Tools (`ip`, `tc`, `ss`, `nstat`, `sysctl`, `tcpdump`, `unshare`) are resolved only from `/usr/sbin`, `/sbin`, `/usr/bin` and `/bin`, never from `PATH`. Device names must match `^px-…`, namespaces must match `^px-…`, and sysctls are limited to `net.*` with alphanumeric values.
* **One run at a time** (global mutex), with a hard cap of 330 s per run. If the client disconnects, the run is cancelled.
* **Always clean up:** the test server is stopped, then the namespaces are deleted, which also removes the veths and qdiscs. This happens in a `defer` on every exit path. At startup and shutdown the worker also sweeps any stale `px-*` namespaces.
* **Lab traffic only:** clients only target `10.77.2.2:8443` inside the topology. External sites are never load-tested.
* **Captures only on lab veths**, with a fixed BPF filter (`udp port 8443 or tcp port 8443`), a 256-byte snap length, 20 000 packets and 60 s maximum, and a 32 MiB file cap.
* **Lab CA:** a dedicated ECDSA CA, name-constrained to `protocolx.test` and `localhost`. It is stored in `PX_LAB_CERT_DIR` and handed to the lab client with `--ca`. It is never installed in an OS trust store, and certificate validation is never disabled. The leaf certificate lives 13 days, which also satisfies WebTransport `serverCertificateHashes`.

## Presets

The presets are LAN, broadband, public Wi-Fi, congested Wi-Fi, 4G-like, 5G-like, satellite-like, high loss, unstable and custom. They are **illustrative laboratory conditions** chosen to show protocol behaviour; they are not measurements of any real network, carrier or provider. They can all be edited, and each one reports `rttTargetMs = 2 × delayMs`.

## Known limitations

* netem jitter can reorder packets on its own, because each packet draws its own delay. The `applied.qdisc` string shows exactly what the kernel accepted.
* veth GSO/TSO can batch segments, which affects packet counts under `rate` limits.
* QUIC loss recovery runs in user space (quic-go). Kernel counters can't see it, so QUIC loss comes from qlog.
* quic-go v0.66 implements only NewReno (with hybrid slow start) for QUIC congestion control, and it isn't selectable per run. The congestion lab reports that rather than claiming BBR or CUBIC for QUIC.
* Connection migration paths are simulated veth paths, not real Wi-Fi or cellular networks.

## Troubleshooting: AppArmor blocks `ip netns add`

On hosts that confine containers with Docker's default AppArmor profile (Ubuntu, Debian and GitHub's runners), the bind mount that `ip netns add` performs can be denied even when `NET_ADMIN` and `SYS_ADMIN` are granted. `GET /api/capabilities` then reports `netns` as unavailable with a permission error. The override removes AppArmor confinement from the lab worker only, without making it privileged or adding capabilities:

```bash
docker compose -f docker-compose.yml -f deploy/compose.lab-apparmor.yml --profile lab up -d --build
```

Prefer a dedicated Linux VM for the lab, and don't use the override on a shared host. `deploy/lab/smoke.sh` runs the same check end to end; CI runs it on every push.
