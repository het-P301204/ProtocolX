# ProtocolX frontend

Next.js (App Router, TypeScript strict, Tailwind v4) interface for ProtocolX. It talks only to the ProtocolX API described in `../docs/API.md` and never fabricates telemetry: a missing capability shows as unavailable, a `null` metric renders as "— not observable", and illustrations / prerecorded captures are labelled as such.

## Run

```bash
npm ci
PX_API_INTERNAL_URL=http://localhost:8080 npm run dev
```

| Variable | Default | Purpose |
| --- | --- | --- |
| `PX_API_INTERNAL_URL` | `http://localhost:8080` | Target of the `/api/*` rewrite. Resolved at **build** time for standalone output. |
| `NEXT_PUBLIC_API_URL` | `/api` | Call the API at another origin instead of through the rewrite. |

## Scripts

| Command | What it does |
| --- | --- |
| `npm run lint` | ESLint (next core-web-vitals + TypeScript + React Compiler rules) |
| `npm run typecheck` | `tsc --noEmit` |
| `npm run test` | Vitest unit tests (`src/test`) — formatters, stats, API client error/null handling, lab limits, event-state derivation, target validation |
| `npm run build` / `npm run start` | Production build (standalone) and server |
| `npm run test:e2e` | Playwright smoke test visiting every sidebar route at desktop and 375 px widths (run `npx playwright install chromium` once) |

## Layout

```
src/app/            routes (one folder per sidebar item, all static)
src/components/ui/  primitives (button, card, badge, form, tabs, table, slider, switch, misc)
src/components/px/  ProtocolX building blocks (CapabilityGate, Val, badges, states, DataTable, StatsTable, assessment widgets)
src/components/viz/ handshake views, playback controls, network path, charts, topology
src/components/shell/ app shell, logo, theme
src/features/       page bodies grouped by sidebar section (labs, inspect, advanced, assurance, research, overview)
src/lib/            typed API client + SSE, formatters, stats, hooks, protocol colours, nav, references
```

## Docker

```bash
docker build --build-arg PX_API_INTERNAL_URL=http://api:8080 -t protocolx-frontend .
```

Multi-stage `node:24-alpine`, Next standalone output, runs as non-root user `px` (uid 10001) on port 3000.
