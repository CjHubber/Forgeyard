# Forgeyard

A fully containerized agentic development platform. A Claude Code instance acts as an AI developer, writing and executing code against application environments.

Conceptually similar to what Devin and Copilot Workspace do commercially.

---

## How it works

Forgeyard runs two persistent services: a Claude Code agent and an MCP server. Claude provisions new docker containers using docker tools exposed by the MCP server and can then develope against them.

Each application environment is two things: a Go app exposing a control API, and a dedicated Mongo instance with named volume. Claude reaches app environments directly over the internal compose network via the control API.

```
claude ──── HTTP ──────────────────► app-1 (control API :8080)
       ──── HTTP ──────────────────► app-2 (control API :8080)
       ──── MCP  ──► forge (mcp) ──► docker.sock
                          │
                          └──► spawns: app-N + mongo-N + volume
```

---

## Demo

Three apps built autonomously by Claude across containers:

![Environments](docs/claude-cli-app-summary.png)
_Three live environments — Todo App, Weather App, and Calculator running simultaneously_

![Todo App](docs/claude-todo-app.png)
_Todo App (app-1) — MongoDB-backed, filter by status, keyboard shortcuts_

![Weather App](docs/claude-weather-app.png)
_Weather App (app-2) — 10 cities, glassmorphism dark UI_

![Calculator](docs/claude-calculator-app.png)
_Calculator (app-3) — iOS-style, full keyboard support_

## Running Locally

```bash
cp .env.example .env
docker compose build
docker compose up

# first run — auth Claude
docker exec -it forgeyard-claude-1 bash
claude
```

You'll need to follow the Claude CLI authorization flow and from there interact with Claude normally through the bash session.

## Security Notice

Forgeyard is a local development tool and is not ready for production use. Spawned containers run without resource limits. The Docker socket is mounted into the Forge container — do not expose Forge to untrusted callers. Do not run this in a multi-tenant environment or expose it to the internet. Also, Claude will absolutely escape the very limited security of this container environment if sufficiently prompted. This could expose local filesystems.
