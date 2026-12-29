// Opens the built dashboard in headless Chrome and fails when it draws nothing.
// A minified build once compiled, passed every check and opened as a blank page.
//   node scripts/check-dashboard.mjs internal/frontend/static
import { spawn } from 'node:child_process'
import { createServer } from 'node:http'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { join, normalize } from 'node:path'

const directory = process.argv[2]
const types = { js: 'text/javascript', css: 'text/css', html: 'text/html', ico: 'image/x-icon' }
const server = createServer(async (request, response) => {
  const path = normalize(new URL(request.url, 'http://localhost').pathname)
  if (path.startsWith('/api/')) return response.writeHead(503).end()
  const name = path === '/' ? 'index.html' : path
  try {
    const body = await readFile(join(directory, name))
    response.writeHead(200, { 'Content-Type': types[name.split('.').pop()] ?? 'application/octet-stream' }).end(body)
  } catch {
    response.writeHead(404).end()
  }
})
await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
const profile = await mkdtemp(join(process.env.TMPDIR ?? '/tmp', 'check-dashboard-'))
const chrome = spawn('google-chrome', ['--headless=new', '--no-sandbox', `--user-data-dir=${profile}`,
  '--virtual-time-budget=10000', '--dump-dom', `http://127.0.0.1:${server.address().port}/`], { stdio: ['ignore', 'pipe', 'ignore'] })
const timer = setTimeout(() => chrome.kill('SIGKILL'), 45000)
let page = ''
chrome.stdout.on('data', (chunk) => (page += chunk))
await new Promise((resolve) => chrome.on('close', resolve))
clearTimeout(timer)
server.close()
await rm(profile, { recursive: true, force: true, maxRetries: 5 }).catch(() => {})
const root = page.match(/<div\b[^>]*\sid="teanode"[^>]*>/)
const drawn = root ? page.slice(root.index + root[0].length) : ''
const isDrawn = drawn !== '' && !drawn.startsWith('</div>')
console.log(isDrawn ? 'the built dashboard draws its page' : 'the built dashboard opens as a BLANK page')
process.exit(isDrawn ? 0 : 1)
