import { createServer } from 'node:http'
import { existsSync, readFileSync, statSync } from 'node:fs'
import { dirname, extname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'
import { base } from '../site.mjs'

export const site = join(dirname(fileURLToPath(import.meta.url)), '..')
const dist = join(site, 'dist')
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.svg': 'image/svg+xml', '.webp': 'image/webp', '.png': 'image/png', '.woff2': 'font/woff2' }

/** Serves the built site on a free port, and gives its address and the function that stops it. */
export async function serve() {
  const server = createServer((req, res) => {
    let file = join(dist, decodeURIComponent(new URL(req.url, 'http://x').pathname).slice(base.length))
    if (existsSync(file) && statSync(file).isDirectory()) file = join(file, 'index.html')
    if (!existsSync(file)) return res.writeHead(404).end()
    res.writeHead(200, { 'Content-Type': types[extname(file)] ?? 'application/octet-stream' }).end(readFileSync(file))
  }).listen(0, '127.0.0.1')
  await new Promise((done) => server.once('listening', done))
  return { address: `http://127.0.0.1:${server.address().port}${base}`, stop: () => server.close() }
}

/** SITE_BROWSER is Chrome's path; without it, the installed Chrome runs. */
export const launch = () => chromium.launch(process.env.SITE_BROWSER ? { executablePath: process.env.SITE_BROWSER, args: ['--no-sandbox'] } : { channel: 'chrome' })
