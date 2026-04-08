const express = require('express')
const { exec } = require('child_process')
const app = express()
app.use(express.json())

const MAX_ENVS = parseInt(process.env.MAX_ENVS) || 5
const NETWORK = process.env.COMPOSE_NETWORK
const APP_IMAGE = process.env.APP_IMAGE
const SECRET = process.env.CONTROL_API_SECRET

if (!NETWORK || !APP_IMAGE || !SECRET) {
  console.error('Missing required environment variables: COMPOSE_NETWORK, APP_IMAGE, CONTROL_API_SECRET')
  process.exit(1)
}

const run = (cmd) => {
  return new Promise((resolve, reject) => {
    exec(cmd, (err, stdout, stderr) => {
      if (err) return reject(stderr || err.message)
      resolve(stdout.trim())
    })
  })
}

const getAppIds = async () => {
  const out = await run(
    `docker ps --filter label=platform.role=app --format '{{.Names}}'`
  )
  return out.split('\n').filter(Boolean)
    .map(n => parseInt(n.replace('app-', '')))
    .filter(n => !isNaN(n))
}

// Tool manifest — Claude reads this on connect
app.get('/mcp', (_, res) => {
  res.json({
    tools: [
      {
        name: 'list_environments',
        description: 'List all live app environments',
        inputSchema: {
          type: 'object',
          properties: {}
        }
      },
      {
        name: 'spawn_environment',
        description: 'Spawn a new app and mongo container pair',
        inputSchema: {
          type: 'object',
          properties: {}
        }
      },
      {
        name: 'teardown_environment',
        description: 'Stop and remove an app environment by id',
        inputSchema: {
          type: 'object',
          properties: {
            id: {
              type: 'string',
              description: 'The environment ID to remove'
            }
          },
          required: ['id']
        }
      }
    ]
  })
})



app.get('/health', (_, res) => {
  res.json({ status: 'ok' })
})

app.get('/environments', async (req, res) => {
  try {
    const out = await run(
      `docker ps --filter label=platform.env=true --format '{"id":"{{.Names}}","status":"{{.Status}}"}'`
    )
    const envs = out
      .split('\n')
      .filter(Boolean)
      .map(line => {
        const parsed = JSON.parse(line)
        return { ...parsed, controlApi: `http://${parsed.id}:3000` }
      })
    res.json({ environments: envs })
  } catch (err) {
    res.status(500).json({ error: err })
  }
})

app.post('/environments/spawn', async (req, res) => {
  try {
    const ids = await getAppIds()
    if (ids.length >= MAX_ENVS) {
      return res.status(429).json({ error: 'Environment cap reached' })
    }
    const nextId = ids.length ? Math.max(...ids) + 1 : 1
    const appName = `app-${nextId}`
    const mongoName = `mongo-${nextId}`
    const volumeName = `mongo-${nextId}-data`

    await run(
      `docker run -d --name ${mongoName} --network ${NETWORK} \
      --label platform.env=true --label platform.id=${nextId} --label platform.role=mongo \
      -v ${volumeName}:/data/db mongo:7`
    )
    await run(
      `docker run -d --name ${appName} --network ${NETWORK} \
      --label platform.env=true --label platform.id=${nextId} --label platform.role=app \
      -e MONGO_URL=mongodb://${mongoName}:27017 \
      -e CONTROL_API_SECRET=${SECRET} \
      ${APP_IMAGE}`
    )
    res.json({
      id: nextId,
      app: appName,
      mongo: mongoName,
      volume: volumeName,
      controlApi: `http://${appName}:3000`
    })
  } catch (err) {
    res.status(500).json({ error: err })
  }
})

app.delete('/environments/:id', async (req, res) => {
  const { id } = req.params
  try {
    await run(`docker rm -f app-${id} mongo-${id}`)
    await run(`docker volume rm mongo-${id}-data`)
    res.json({ removed: id })
  } catch (err) {
    res.status(500).json({ error: err })
  }
})

app.listen(3000, () => {
  console.log('Forge MCP Server is running on Port 3000')
})