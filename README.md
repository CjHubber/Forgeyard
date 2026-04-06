# Forgeyard

A fully containerized agentic development platform. A Claude Code instance acts as an AI developer, writing and executing code against isolated, ephemeral application environments — all without touching the host machine.

Conceptually similar to what Devin and Copilot Workspace do commercially, built from first principles.

---

## How it works

Forgeyard runs two persistent services: a Claude Code agent and a Forge MCP server. Claude writes code. The Forge server owns all infrastructure — it's the only service with Docker socket access, and it's responsible for spawning, introspecting, and tearing down application environments on demand.

Each application environment is a pair of containers: a Node app container exposing a thin HTTP control API, and a dedicated Mongo instance with its own named volume. Claude reaches app environments over the internal Compose network via the control API. It never touches Docker directly.

```
claude ──── HTTP ──────────────────► app-1 (control API)
       ──── HTTP ──────────────────► app-2 (control API)
       ──── MCP  ──► forge (mcp) ──► docker.sock
                          │
                          └──► spawns: app-N + mongo-N + volume
```

---

## Architecture

### Services

**claude** — Claude Code agent container. Authenticates via OAuth token. Communicates with app environments over HTTP and with the Forge server via MCP. No Docker socket access, no host bind mounts.

**forge** — The MCP server and Docker control plane. Exposes a small HTTP API wrapping Docker CLI calls. Owns the spawn gate — enforces environment caps and sequential naming. The only service with docker.sock access.

**app-N** — Ephemeral Node environments spawned by Forge. Each exposes a control API with four endpoints: `/write`, `/read`, `/exec`, `/tree`. Auth via shared secret. Paired with a dedicated Mongo instance.

**mongo-N** — Dedicated Mongo instance per app environment. Connected to its app container on the internal network. Backed by a named volume that persists until the environment is explicitly torn down.

---

## Forge MCP API

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/health` | Liveness check |
| `GET` | `/environments` | List all live app environments |
| `POST` | `/environments/spawn` | Spawn a new app + mongo pair |
| `DELETE` | `/environments/:id` | Tear down an environment and its volume |

Environments are labeled at spawn time (`platform.env=true`, `platform.id=N`) so Forge can introspect live state directly from Docker — no external registry needed.

---

## App Control API

Each app environment exposes a control API on port 3000 authenticated via `CONTROL_API_SECRET`.

| Method | Endpoint | Description |
|--------|----------|-------------|
| `POST` | `/write` | Write a file at a given path |
| `GET` | `/read` | Read a file |
| `POST` | `/exec` | Run a shell command, returns stdout/stderr |
| `GET` | `/tree` | List all files in the container |

---

## Getting started

### Prerequisites

- Docker

That's it. Nothing is installed on the host.

### Setup

Clone the repo and create your `.env` from the example:

```bash
git clone https://github.com/yourname/forgeyard.git
cd forgeyard
cp .env.example .env
```

Generate your Claude OAuth token. This spins up the Claude container interactively — no local Claude install needed:

```bash
docker compose run --rm claude claude setup-token
```

Copy the token into `.env`. The token lasts approximately one year. Every user generates their own the same way.

Fill in the remaining variables:

```bash
CLAUDE_CODE_OAUTH_TOKEN=your_token_here
CONTROL_API_SECRET=your_secret_here
```

### Run

```bash
docker compose up --build
```

---

## Environment variables

| Variable | Required | Description |
|----------|----------|-------------|
| `CLAUDE_CODE_OAUTH_TOKEN` | Yes | OAuth token from `claude setup-token` |
| `CONTROL_API_SECRET` | Yes | Shared secret between Forge and app containers |
| `COMPOSE_NETWORK` | No | Internal network name (default: `docker-claude_internal`) |
| `APP_IMAGE` | No | App base image name (default: `docker-claude-app`) |

---

## Project structure

```
forgeyard/
├── app/
│   ├── Dockerfile        # Node app base image with control API
│   └── package.json
├── claude/
│   └── Dockerfile        # Claude Code agent
├── mcp/
│   ├── Dockerfile        # Forge MCP server
│   ├── index.js
│   └── package.json
├── .env.example
└── compose.yml
```

---

## Design decisions

**Host is fully protected.** No socket mounting on Claude, no bind mounts to the host filesystem. The host runs Docker and nothing else.

**Claude never touches Docker infrastructure.** Forge owns all privileged operations. Claude declares intent; Forge acts on it.

**Spawn gate.** Forge enforces a configurable environment cap before executing any spawn. A 429 is returned if the cap is reached, preventing runaway agent behavior.

**No external registry.** Environment state is derived directly from Docker via labeled container introspection. No database, no sidecar, no sync issues.

**Control API over volumes.** Cross-container file operations go through the HTTP control API, not shared volumes or SSH. Cleaner, auditable, and consistent with the HTTP-only communication model.

**Per-environment Mongo.** Each app environment gets its own Mongo instance and named volume. Environments are fully isolated from each other.
