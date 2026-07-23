# csmoments.org

Upload your CS2 (Counter-Strike 2) `.dem` replay files, get them compressed and parsed
automatically, browse per-match stats, and download the compressed demo or its text
event log back whenever you need them.

## Features

- **Email/password accounts** with argon2id-hashed passwords and cookie-based sessions.
- **Demo upload** with streaming multipart handling and a hard, transactionally-enforced
  storage quota (one shared limit, not per-user) — uploads are rejected cleanly once the
  server is full.
- **Background processing pipeline**: every uploaded demo is zstd-compressed and parsed
  (via [demoinfocs-golang](https://github.com/markus-wa/demoinfocs-golang)) into a plain
  text event log *and* structured per-match stats — map, score, round-by-round timeline,
  and a full player scoreboard (K/D/A, ADR, entry kills, an approximate rating).
- **Presigned downloads** — the API never proxies file bytes itself; it hands out
  short-lived, signed URLs straight to storage for both the compressed demo and the
  text log.
- Crash-safe: a server restart mid-processing recovers cleanly instead of leaving demos
  stuck or leaking quota.

## Architecture

```
                         ┌─────────────┐
   csmoments.org ───────▶│    Caddy    │  automatic TLS, serves the SPA, proxies /api
                         └──────┬──────┘
                    ┌───────────┴───────────┐
                    ▼                       ▼
            ┌───────────────┐       static frontend (dist/)
            │   Go backend   │
            │ (api + worker) │
            └───┬───────┬────┘
                │        │
                ▼        ▼
          ┌─────────┐  ┌───────────────┐
          │ Postgres │  │ S3-compatible │──▶ swappable for Yandex Object Storage + CDN
          │(metadata)│  │   storage     │     by config alone, no code changes
          └─────────┘  └───────────────┘
```

One Go binary handles both the HTTP API and the background processing worker
(`SERVER_ROLE=api|worker|all`); storage is an interface with a single S3-compatible
implementation, currently pointed at [SeaweedFS](https://github.com/seaweedfs/seaweedfs)
for self-hosted Phase 1 deployments. See [CLAUDE.md](CLAUDE.md) for the full
architectural write-up (processing pipeline, quota accounting, parsing quirks, auth
model) if you're working on the code.

## Tech stack

- **Backend**: Go, `net/http` (no framework), [pgx](https://github.com/jackc/pgx) /
  PostgreSQL, [aws-sdk-go-v2](https://github.com/aws/aws-sdk-go-v2) for S3-compatible
  storage, [klauspost/compress](https://github.com/klauspost/compress) for zstd,
  [demoinfocs-golang](https://github.com/markus-wa/demoinfocs-golang) for demo parsing.
- **Frontend**: React, TypeScript, Vite, Tailwind CSS, React Router.
- **Infrastructure**: Docker Compose, Caddy (reverse proxy + automatic TLS), SeaweedFS
  (S3-compatible object storage).

## Getting started

Requires Docker and Docker Compose.

```bash
git clone https://github.com/RuNick7/csmoments.git
cd csmoments/deploy

cp .env.example .env
# then edit .env: set a real POSTGRES_PASSWORD and generate a
# STORAGE_ACCESS_KEY / STORAGE_SECRET_KEY pair

cp seaweedfs/s3.json.example seaweedfs/s3.json
# then edit seaweedfs/s3.json with the same access/secret key you put in .env

docker compose up -d --build
```

This brings up Postgres, SeaweedFS, the Go backend (API + worker), and Caddy in front of
everything. By default `DOMAIN` is `localhost`, so Caddy issues itself a
locally-trusted certificate via its internal CA — open `https://localhost`. To deploy for
real, set `DOMAIN=csmoments.org` (or your own domain) in `.env`; Caddy will request a
real certificate automatically.

Rebuild a single service after a code change instead of the whole stack:

```bash
docker compose up -d --build api     # backend change
docker compose up -d --build caddy   # frontend change
```

## Local development (without Docker)

**Backend** (`backend/`) — needs a reachable Postgres and S3-compatible endpoint; see
`internal/config/config.go` for the full list of environment variables and defaults.

```bash
cd backend
go build ./...
go test ./...
DATABASE_URL=postgres://... STORAGE_ENDPOINT=http://... STORAGE_ACCESS_KEY=... STORAGE_SECRET_KEY=... go run ./cmd/server
```

Migrations run automatically on every startup — there's no separate migrate step.

**Frontend** (`frontend/`):

```bash
cd frontend
npm install
npm run dev   # http://localhost:5173, proxies /api to http://127.0.0.1:8080
```

## Testing against a real demo

Drop a real CS2 `.dem` file into `testdata/` (gitignored, not committed) and:

```bash
cd backend
go test ./internal/processing/... -run TestParseDemo_RealFile -v
```

This runs the actual parser against it and reports map name, score, duration, and the
full per-player scoreboard — the test is skipped automatically if `testdata/` is empty.

## Project layout

```
backend/     Go API + background worker (single binary, cmd/server)
frontend/    React + Vite + TypeScript SPA
deploy/      docker-compose stack: Postgres, SeaweedFS, the Go binary, Caddy
testdata/    gitignored .dem files for local testing
```

## Roadmap

Phase 1 (current): single-server deployment, self-hosted storage, a hard shared quota.
Phase 2: swap storage for Yandex Object Storage behind Yandex Cloud CDN — the storage
layer is deliberately built so this is a configuration change, not a rewrite.
