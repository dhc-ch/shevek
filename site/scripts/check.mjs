// Checks the built site: every internal link and anchor exists, links to the repository name a file it has,
// nothing loads from another host, and each page has a title, a description and the trademark notice.
// The home page's install commands must be the README's, and its times those of docs/benchmarks.md.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { base, origin, repo } from '../site.mjs'

const site = join(dirname(fileURLToPath(import.meta.url)), '..')
const dist = join(site, 'dist')
const root = join(site, '..')
const files = readdirSync(dist, { recursive: true }).map((f) => f.replaceAll('\\', '/')).filter((f) => f.endsWith('.html'))
const html = new Map(files.map((f) => [f, readFileSync(join(dist, f), 'utf8')]))
const ids = new Map([...html].map(([f, text]) => [f, new Set([...text.matchAll(/\sid="([^"]*)"/g)].map((m) => m[1]))]))
const decode = (s) => decodeURIComponent(s.replaceAll('&amp;', '&'))
const errors = []

for (const [file, text] of html) {
  const fail = (why) => errors.push(`${file}: ${why}`)
  if (!/<title>[^<]+<\/title>/.test(text)) fail('no title')
  if (file !== '404.html' && !/<meta name="description" content="[^"]+"/.test(text)) fail('no description')
  if (!text.includes('trademarks of Red Hat')) fail('no trademark notice')
  for (const [, tag, attributes] of text.matchAll(/<(script|link|img|source|iframe|video)\s([^>]*)>/g)) {
    if (tag === 'link' && /rel="(canonical|alternate|sitemap)"/.test(attributes)) continue
    for (const [, url] of attributes.matchAll(/(?:src|href|srcset|poster)="([^"]*)"/g)) if (/^(https?:)?\/\//.test(url) && !url.startsWith(origin)) fail(`loads ${url}`)
  }
  for (const [tag, raw] of text.matchAll(/<(?:a|img|link|script)\s[^>]*?(?:href|src)="([^"]*)"/g)) {
    if (file === '404.html' && tag.includes('canonical')) continue
    const url = decode(raw)
    const inRepo = url.match(new RegExp(`^${repo}/(?:blob|tree|edit)/main/([^#?]+)`))
    if (inRepo && !existsSync(join(root, inRepo[1]))) fail(`${url}: no such file in the repository`)
    if (/^([a-z]+:|\/\/)/.test(url) && !url.startsWith(origin + base)) continue
    const { pathname, hash } = new URL(url, `${origin}${base}${file.replace(/index\.html$/, '')}`)
    if (!pathname.startsWith(base)) {
      fail(`${url}: outside ${base}`)
      continue
    }
    let target = pathname.slice(base.length)
    if (target === '' || target.endsWith('/')) target += 'index.html'
    if (!existsSync(join(dist, target)) || statSync(join(dist, target)).isDirectory()) fail(`${url}: no such page`)
    else if (hash && ids.has(target) && !ids.get(target).has(decode(hash.slice(1)))) fail(`${url}: no such heading`)
  }
}

const home = html.get('index.html')
const readme = readFileSync(join(root, 'README.md'), 'utf8').split('\n')
const text = (markup) => markup.replaceAll('&quot;', '"').replaceAll('&#34;', '"').replaceAll('&#39;', "'").replaceAll('&lt;', '<').replaceAll('&gt;', '>').replaceAll('&amp;', '&')
for (const [, commands] of home.matchAll(/<pre[^>]*>([^<]*)<\/pre>/g))
  for (const line of text(commands).split('\n')) if (!readme.includes(line)) errors.push(`index.html: not in the README: ${line}`)
const measured = readFileSync(join(root, 'docs/benchmarks.md'), 'utf8')
const times = [...home.matchAll(/<em[^>]*>([\d,]+) ms<\/em>/g)].map((m) => m[1])
for (let i = 0; i < times.length; i += 2) if (!new RegExp(`\\| ${times[i]} / [\\d,]+ ms \\| ${times[i + 1]} / `).test(measured)) errors.push(`index.html: ${times[i]} and ${times[i + 1]} ms are not in docs/benchmarks.md`)
if (!times.length) errors.push('index.html: no measured times')
for (const e of [...new Set(errors)]) console.error(e)
console.log(`${files.length} pages checked, ${errors.length} problems`)
process.exit(errors.length ? 1 : 0)
