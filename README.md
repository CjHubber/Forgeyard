# Forgeyard

A fully containerized agentic development platform. A Claude Code instance acts as an AI developer, writing and executing code against isolated, ephemeral application environments — all without touching the host machine.

Conceptually similar to what Devin and Copilot Workspace do commercially, built from first principles.

---

## How it works

Forgeyard runs two persistent services: a Claude Code agent and a Forge MCP server. Claude writes code. The Forge server owns all infrastructure — it's the only service with Docker socket access, and it's responsible for spawning, introspecting, and tearing down application environments on demand.

Each application environment is a pair of containers: a Node app container exposing a thin HTTP control API, and a dedicated Mongo instance with its own named volume. Claude reaches app environments directly over the internal Compose network via the control API. It never touches Docker directly.

```
claude ──── HTTP ──────────────────► app-1 (control API)
       ──── HTTP ──────────────────► app-2 (control API)
       ──── MCP  ──► forge (mcp) ──► docker.sock
                          │
                          └──► spawns: app-N + mongo-N + volume
```

---

## Demo

Three CLI apps built autonomously by Claude across isolated environments:

![Environments](docs/environments.png)
*Claude managing three live environments simultaneously*

![Test Results](docs/tests.png)
*35 tests across all three apps — all green*

![Todo CLI](docs/todo.png)  
*Todo CLI running in app-2, built and tested by Claude*


## Architecture

### Services

**claude** — Claude Code agent container. Authenticates via CLI login flow. Communicates with app environments over HTTP using the control API secret injected at runtime. Communicates with Forge via MCP.

**forge** — The MCP server and Docker control plane. Exposes MCP tools and a REST API wrapping Docker CLI calls. Owns the spawn gate — enforces environment caps and sequential naming. 

**app-N** — Ephemeral Node environments spawned by Forge. Each exposes a control API with four endpoints: `/write`, `/read`, `/exec`, `/tree`. Auth via shared secret injected at spawn time. Paired with a dedicated Mongo instance.

**mongo-N** — Dedicated Mongo instance per app environment. Connected to its app container on the internal network. Backed by a named volume that persists until the environment is explicitly torn down.

---

## Forge API

### MCP tools

Claude interacts with Forge via MCP over HTTP. Three tools are exposed:

| Tool | Description |
|------|-------------|
| `list_environments` | List all live app environments |
| `spawn_environment` | Spawn a new app + mongo container pair |
| `teardown_environment` | Stop and remove an environment by id |

### REST endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/health` | Liveness check |
| `GET` | `/mcp` | MCP tool manifest |
| `POST` | `/mcp` | MCP tool invocation |
| `GET` | `/environments` | List all live environments |
| `POST` | `/environments/spawn` | Spawn a new environment |
| `DELETE` | `/environments/:id` | Tear down an environment and its volume |

Environments are labeled at spawn time (`platform.env=true`, `platform.role=app|mongo`, `platform.id=N`) so Forge can introspect live state directly from Docker — no external registry needed. ID assignment filters by `platform.role=app` only, preventing mongo containers from causing naming collisions.

---

## App control API

Each app environment exposes a control API on port 3000 authenticated via `x-secret` header.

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

### Setup

Clone the repo and create your `.env` from the example:

```bash
git clone https://github.com/yourname/forgeyard.git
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
COMPOSE_NETWORK=forgeyard_internal
APP_IMAGE=forgeyard-app
```

### Run

```bash
docker compose up --build
```

On first run, exec into the Claude container and complete the auth flow:

```bash
docker compose exec -it claude /bin/bash
claude
```

Follow the browser auth flow. Once authenticated Claude will have access to the Forge MCP tools and full context of the platform via `CLAUDE.md`.

---

## Environment variables

| Variable | Required | Description |
|----------|----------|-------------|
| `CONTROL_API_SECRET` | Yes | Shared secret between Claude, Forge, and app containers |
| `COMPOSE_NETWORK` | Yes | Internal network name — matches your project directory name |
| `APP_IMAGE` | Yes | App base image name built by Compose |
| `MAX_ENVS` | No | Max concurrent environments (default: 5) |

---

## Project structure

```
forgeyard/
├── app/
│   ├── Dockerfile        # node:20-slim, curl, control API
│   ├── index.js          # Control API — write, read, exec, tree
│   └── package.json
├── claude/
│   ├── CLAUDE.md         # Platform context injected at Claude startup
│   ├── Dockerfile        # node:20, curl, Claude Code, MCP config
│   └── settings.json     # MCP server config — copied to /root/.claude/settings.json
├── mcp/
│   ├── Dockerfile        # node:20-slim, curl, docker CLI
│   ├── index.js          # Forge MCP server and Docker control plane
│   └── package.json
├── .env
├── .env.example
├── .gitignore
└── compose.yml
```


---

## Design decisions

**Host is fully protected.** No socket mounting on Claude, no bind mounts to the host filesystem. The host runs Docker and nothing else.

**Claude never touches Docker infrastructure.** Forge owns all privileged operations. Claude declares intent via MCP tools or REST; Forge acts on it.

**Spawn gate.** Forge enforces a configurable environment cap before executing any spawn. A 429 is returned if the cap is reached, preventing runaway agent behavior.

**Collision-safe ID assignment.** Environment IDs are derived by inspecting only app-role containers, not mongo containers. This prevents ID collisions when multiple environments exist.

**No external registry.** Environment state is derived directly from Docker via labeled container introspection. No database, no sidecar, no sync issues.

**Control API over volumes.** Cross-container file operations go through the HTTP control API, not shared volumes or SSH. Cleaner, auditable, and consistent with the HTTP-only communication model.

**Per-environment Mongo.** Each app environment gets its own Mongo instance and named volume. Environments are fully isolated from each other.

**Secret injection at runtime.** The control API secret is passed to Claude and app containers via environment variables at compose time — Claude can authenticate directly against app container control APIs without routing through Forge.

**Platform context via CLAUDE.md.** Claude reads `CLAUDE.md` at startup, giving it full awareness of the Forge API surface, control API endpoints, and expected workflow without requiring manual instruction each session.

---

## Known issues

**Duplicate app-1 on first spawn.** The compose `app` service definition builds and tags the base image but also starts an `app-1` container. When Claude spawns its first environment it collides with that name. Teardown the compose app container before letting Claude spawn, or rename the compose service to avoid the conflict. This will be resolved in a follow-up.

## Security notice

Forgeyard is a local development tool and is not ready for production use. 
The control API secret is a shared static token, the Docker socket is mounted 
into the orchestration layer, the endpoints still use 'x-header*' authorization and spawned containers run without resource limits 
or network egress restrictions. Do not expose this to the internet or run it in 
a multi-tenant environment.

No seriously. The Docker socket mounted into the Forge container is accessible to Claude via 
the /exec endpoint on the MCP server's filesystem. Claude can potentially 
discover and interact with Docker directly if prompted to do so.
