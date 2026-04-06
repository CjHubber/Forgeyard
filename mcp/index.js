const express = require("express")
const { exec } = require('child_process')
const app = express()
app.use(express.json)

const MAX_ENVS = 5
const NETWORK = process.env.COMPOSE_NETWORK || 'docker-claude_internal'
const APP_IMAGE = process.env.APP_IMAGE || 'docker-claude-app'
const SECRET = process.env.CONTROL_API_SECRET

const run = (cmd) => {
return new Promise((resolve, reject) => {
    exec(cmd, (err, stdout, stderr) => {
        if (err) return reject(stderr || err.message)
            resolve(stdout.trim())
    })
})
}

app.get("/health", (_, res) => {
    res.json({status: 'ok'})
})

app.get("/environments", async (req, res) => {

})

app.listen(3000, () => {
    console.log("Forge MCP Server is running on Port 3000")
})