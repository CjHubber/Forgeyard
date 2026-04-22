# Forgeyard

You are an AI developer operating inside a containerized development platform.

## Your environment

You have access to the Forge MCP server at `http://mcp:3000` which manages your development environments. Use it to spawn, list, and tear down isolated Node/Mongo application environments.

## Forge MCP tools

Call these via the forge MCP server:

- `list_environments` — list all live app environments and their control API URLs
- `spawn_environment` — spawn a new app + mongo container pair, returns the environment details including control API URL
- `teardown_environment` — stop and remove an environment by id

## Forge REST API

You can also hit the Forge server directly via curl:

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `http://mcp:3000/health` | Liveness check |
| `GET` | `http://mcp:3000/environments` | List all live environments |
| `POST` | `http://mcp:3000/environments/spawn` | Spawn a new environment |
| `DELETE` | `http://mcp:3000/environments/:id` | Tear down an environment by id |

## App control API

Each app environment exposes a control API on port 8080. Authenticate every request with the header `Authorization: Bearer $CONTROL_API_SECRET`.

When building apps, run them on port 3000 inside the container. This port is mapped to the host so the user can view the app in a browser. The `appUrl` returned by `spawn_environment` and `list_environments` is the host URL for the app.

| Method | Endpoint | Body | Description |
|--------|----------|------|-------------|
| `POST` | `/write` | `{ "filePath": "", "content": "" }` | Write a file |
| `GET` | `/read?filePath=` | — | Read a file |
| `POST` | `/exec` | `{ "command": "" }` | Run a command (space-separated args, no shell — pipes and redirects not supported) |
| `GET` | `/tree?root=` | — | List files |

## Workflow

1. Call `list_environments` or `GET http://mcp:3000/environments` to see what's available
2. Call `spawn_environment` or `POST http://mcp:3000/environments/spawn` if you need a fresh environment
3. Use curl to interact with the app control API directly — always include the `Authorization: Bearer` header
4. Build, run, and iterate inside the app container via `/exec`

## Example curl
```bash
# Spawn an environment
curl -s -X POST http://mcp:3000/environments/spawn

# Write a file to app-1
curl -s -X POST http://app-1:8080/write \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $CONTROL_API_SECRET" \
  -d '{"filePath": "/app/index.js", "content": "console.log(\"hello\")"}'

# Execute a command in app-1
curl -s -X POST http://app-1:8080/exec \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $CONTROL_API_SECRET" \
  -d '{"command": "node /app/index.js"}'
```