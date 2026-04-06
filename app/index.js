const express = require('express')
const fs = require('fs')
const path = require('path')
const { exec } = require('child_process')
const app = express()
app.use(express.json())

const SECRET = process.env.CONTROL_API_SECRET

const auth = (req, res, next) => {
if (req.headers['x-secret'] !== SECRET) {
    return res.status(401).json({error: 'Unauthorized'})
}
next()
}

app.use(auth)


app.post('/write', (req, res) => {
  const { filePath, content } = req.body

  if (!filePath || content === undefined) {
    return res.status(400).json({ error: 'filePath and content required' })
  }

  try {
    fs.mkdirSync(path.dirname(filePath), { recursive: true })
    fs.writeFileSync(filePath, content, 'utf8')
    res.json({ written: filePath })
  } catch (err) {
    res.status(500).json({ error: err.message })
  }
})


app.get('/read', (req, res) => {
  const { filePath } = req.query

  if (!filePath) {
    return res.status(400).json({ error: 'filePath required' })
  }

  try {
    const content = fs.readFileSync(filePath, 'utf8')
    res.json({ filePath, content })
  } catch (err) {
    res.status(500).json({ error: err.message })
  }
})


app.post('/exec', (req, res) => {
  const { command } = req.body

  if (!command) {
    return res.status(400).json({ error: 'command required' })
  }

  exec(command, { timeout: 10000 }, (err, stdout, stderr) => {
    res.json({
      stdout: stdout.trim(),
      stderr: stderr.trim(),
      exitCode: err ? err.code : 0
    })
  })
})


app.get('/tree', (req, res) => {
  const root = req.query.root || '/app'

  exec(`find ${root} -not -path '*/node_modules/*'`, (err, stdout) => {
    if (err) return res.status(500).json({ error: err.message })
        
    const files = stdout.trim().split('\n').filter(Boolean)
    res.json({ root, files })
  })
})

app.listen(3000, () => console.log('Control API running on port 3000'))