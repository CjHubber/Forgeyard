# Forgeyard

A fully containerized agentic development platform. A Claude Code instance acts as an AI developer, writing and executing code against isolated, ephemeral application environments — all without touching the host machine.

Conceptually similar to what Devin and Copilot Workspace do commercially, built from first principles.

---

## How it works

Forgeyard runs two persistent services: a Claude Code agent and a Forge MCP server. Claude writes code. The Forge server owns all infrastructure — it's the only service with Docker socket access, and it's responsible for spawning, introspecting, and tearing down application environments on demand.

Each application environment is a pair of containers: a Go app container exposing a thin HTTP control API, and a dedicated Mongo instance with its own named volume. Claude reaches app environments directly over the internal Compose network via the control API. It never touches Docker directly.

```
claude ──── HTTP ──────────────────► app-1 (control API :8080)
       ──── HTTP ──────────────────► app-2 (control API :8080)
       ──── MCP  ──► forge (mcp) ──► docker.sock
                          │
                          └──► spawns: app-N + mongo-N + volume
```

---

## Demo

Three apps built autonomously by Claude across isolated environments:

![Environments](docs/claude-cli-app-summary.png)
*Three live environments — Todo App, Weather App, and Calculator running simultaneously*

![Todo App](docs/claude-todo-app.png)
*Todo App (app-1) — MongoDB-backed, filter by status, keyboard shortcuts*

![Weather App](docs/claude-weather-app.png)
*Weather App (app-2) — 10 cities, glassmorphism dark UI*

![Calculator](docs/claude-calculator-app.png)
*Calculator (app-3) — iOS-style, full keyboard support*

---

## Architecture

### Services

**claude** — Claude Code agent container. Authenticates via CLI login flow. Communicates with app environments over HTTP using `Authorization: Bearer` with the shared secret injected at runtime. Communicates with Forge via MCP (JSON-RPC 2.0 over HTTP).

**forge** — The MCP server and Docker control plane. Exposes a compliant MCP HTTP endpoint and a REST convenience API. Owns the spawn gate — enforces environment caps and sequential naming. Written in Go.

**app-N** — Ephemeral Go environments spawned by Forge. Each exposes a control API on port 8080 with four endpoints: `/write`, `/read`, `/exec`, `/tree`. Authenticated via `Authorization: Bearer`. Paired with a dedicated Mongo instance and mapped to a host port (`localhost:900N`) for browser inspection.

**mongo-N** — Dedicated Mongo instance per app environment. Connected to its app container on the internal network. Backed by a named volume that persists until the environment is explicitly torn down.

---

## Forge API

### MCP

Claude interacts with Forge via a compliant MCP HTTP transport (JSON-RPC 2.0). The `/mcp` endpoint handles the full protocol lifecycle: `initialize`, `tools/list`, and `tools/call`.

| Tool | Description |
|------|-------------|
| `list_environments` | List all live app environments |
| `spawn_environment` | Spawn a new app + mongo container pair |
| `teardown_environment` | Stop and remove an environment by id |

### REST endpoints

Available for direct inspection and scripting:

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/health` | Liveness check |
| `POST` | `/mcp` | MCP JSON-RPC endpoint (Claude uses this) |
| `GET` | `/mcp` | MCP SSE stream for server-initiated messages |
| `GET` | `/environments` | List all live environments |
| `POST` | `/environments/spawn` | Spawn a new environment |
| `DELETE` | `/environments/:id` | Tear down an environment and its volume |

Environments are labeled at spawn time (`platform.env=true`, `platform.role=app|mongo`, `platform.id=N`) so Forge can introspect live state directly from Docker — no external registry needed.

---

## App control API

Each app environment exposes a control API on port 8080, authenticated via `Authorization: Bearer $CONTROL_API_SECRET`.

| Method | Endpoint | Body / Params | Description |
|--------|----------|---------------|-------------|
| `GET` | `/health` | — | Liveness check |
| `POST` | `/write` | `{ "filepath": "", "content": "" }` | Write a file — restricted to `/app` |
| `GET` | `/read` | `?filePath=` | Read a file |
| `POST` | `/exec` | `{ "command": "" }` | Run a command (space-separated args, no shell) |
| `GET` | `/tree` | `?root=` | List files under a directory (default `/app`) |

**Security constraints:**
- `/write` rejects any path outside `/app` (path traversal protected)
- `/exec` uses direct `execve` — no shell, no pipes, no redirects. Commands are space-split into argv.

---

## Getting started

### Prerequisites

- Docker

### Setup

Clone the repo and create your `.env` from the example:

```bash
git clone https://github.com/CjHubber/Forgeyard.git
cd forgeyard
cp .env.example .env
```

Generate a control API secret:

```bash
openssl rand -hex 32
```

Fill in `.env`:

```
CONTROL_API_SECRET=your_secret_here
```

### Build the app image

The app image is a build-only service (it doesn't start automatically):

```bash
docker compose build
```

### Run

```bash
docker compose up
```

On first run, exec into the Claude container and complete the auth flow:

```bash
docker exec -it forgeyard-claude-1 bash
claude
```

Follow the browser auth flow. Once authenticated Claude will have access to the Forge MCP tools and full platform context via `CLAUDE.md`.

### Tear down

Stop the platform:
```bash
docker compose down
```

Full nuke (removes all spawned environments and volumes):
```bash
docker compose down && \
docker rm -f $(docker ps -aq --filter "label=platform.env=true") 2>/dev/null; \
docker volume rm $(docker volume ls -q | grep mongo) 2>/dev/null; \
echo "Done"
```

---

## Environment variables

| Variable | Required | Description |
|----------|----------|-------------|
| `CONTROL_API_SECRET` | Yes | Shared secret between Claude, Forge, and app containers |
| `MAX_ENVS` | No | Max concurrent environments (default: 5) |

`COMPOSE_NETWORK` and `APP_IMAGE` are hardcoded in `compose.yml` (`forgeyard_internal` and `forgeyard-app`) and don't need to be set in `.env`.

---

## Project structure

```
forgeyard/
├── app/
│   ├── .dockerignore
│   ├── Dockerfile        # Multi-stage Go build — Alpine runtime
│   ├── main.go           # Control API — write, read, exec, tree
│   ├── go.mod
│   └── go.sum
├── claude/
│   ├── CLAUDE.md         # Platform context injected at Claude startup
│   ├── Dockerfile        # node:20, Claude Code CLI
│   └── settings.json     # MCP server config — forge at http://mcp:3000/mcp
├── docs/
│   ├── claude-calculator-app.png
│   ├── claude-cli-app-summary.png
│   ├── claude-todo-app.png
│   └── claude-weather-app.png
├── mcp/
│   ├── Dockerfile        # Multi-stage Go build — Alpine runtime with docker-cli
│   ├── main.go           # Forge MCP server — JSON-RPC 2.0 + Docker control plane
│   ├── go.mod
│   └── go.sum
├── .env.example
├── .gitignore
└── compose.yml
```

---

## Design decisions

**Host is fully protected.** No socket mounting on Claude, no bind mounts to the host filesystem. The host runs Docker and nothing else.

**Claude never touches Docker directly.** Forge owns all privileged operations. Claude declares intent via MCP tools; Forge acts on it.

**Compliant MCP transport.** The Forge server implements the full MCP HTTP protocol — JSON-RPC 2.0 lifecycle (initialize → tools/list → tools/call) with SSE support. Claude connects to it as a standard MCP server.

**No shell in the control API.** `/exec` uses `execve` directly — no `sh -c`, no pipes, no redirects. This limits Claude's ability to chain commands or exfiltrate data through shell features.

**Write path restriction.** `/write` cleans and validates all paths against `/app` before touching the filesystem, blocking path traversal attempts.

**Spawn gate.** Forge enforces a configurable environment cap before executing any spawn. A 429 is returned if the cap is reached, preventing runaway agent behavior.

**Host port mapping.** Each spawned app container is mapped to a deterministic host port (`localhost:900N`). Returned in spawn responses and list output so environments are directly accessible in a browser.

**Collision-safe ID assignment.** Environment IDs are derived by inspecting only app-role containers. This prevents ID collisions when multiple environments exist.

**No external registry.** Environment state is derived directly from Docker via labeled container introspection. No database, no sidecar, no sync issues.

**Per-environment Mongo.** Each app environment gets its own Mongo instance and named volume. Environments are fully isolated from each other.

**Secret injection at runtime.** The control API secret is passed to app containers at spawn time via environment variable. Claude authenticates directly against app containers — requests don't route through Forge.

**Platform context via CLAUDE.md.** Claude reads `CLAUDE.md` at startup, giving it full awareness of the Forge API surface, control API endpoints, and expected workflow without requiring manual instruction each session.

---

## Security notice

Forgeyard is a local development tool and is not ready for production use. Spawned containers run without resource limits or network egress restrictions. The Docker socket is mounted into the Forge container — do not expose Forge to untrusted callers. Do not run this in a multi-tenant environment or expose it to the internet.
