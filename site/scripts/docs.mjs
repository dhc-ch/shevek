// Turns the repository's docs/ into Starlight's pages, at each build: titles become front matter, links
// between pages become the site's, and links to other files go to GitHub. The two README indexes make the sidebar.
import { cpSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join, posix } from 'node:path'
import { fileURLToPath } from 'node:url'
import { base, repo } from '../site.mjs'

const site = join(dirname(fileURLToPath(import.meta.url)), '..')
const root = join(site, '..')
const out = join(site, 'src/content/docs/docs')

const pages = readdirSync(join(root, 'docs'), { recursive: true })
  .map((p) => 'docs/' + p.replaceAll('\\', '/'))
  .filter((p) => p.endsWith('.md') && !p.startsWith('docs/history/'))
const slug = (page) => page.toLowerCase().replace(/(^|\/)readme\.md$/, '').replace(/\.md$/, '')

const LINK = /(`+)[^`]*?\1|\]\(([^)\s]+)((?:\s+"[^"]*")?)\)/g

function rewrite(page, target) {
  if (/^([a-z][a-z0-9+.-]*:|#)/.test(target)) return target
  const [path, anchor] = target.split('#')
  const file = posix.normalize(posix.join(posix.dirname(page), path)).replace(/\/$/, '')
  if (pages.includes(file)) return `${base}${slug(file)}/${anchor ? '#' + anchor : ''}`
  if (/\.(png|svg|webp)$/.test(file)) {
    const copy = join(out, posix.relative('docs', file))
    mkdirSync(dirname(copy), { recursive: true })
    cpSync(join(root, file), copy)
    return './' + path
  }
  const kind = statSync(join(root, file)).isDirectory() ? 'tree' : 'blob'
  return `${repo}/${kind}/main/${file}${anchor ? '#' + anchor : ''}`
}

/** The page's lines outside fenced code go through change; the others stay. */
function outsideCode(text, change) {
  let fence = null
  return text
    .split('\n')
    .map((line) => {
      const mark = line.match(/^\s*(`{3,}|~{3,})/)?.[1]
      if (fence) {
        if (mark?.startsWith(fence)) fence = null
        return line
      }
      if (mark) {
        fence = mark
        return line
      }
      return change(line)
    })
    .join('\n')
}

const plain = (md) => md.replace(/\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/[`*]/g, '').replace(/\s+/g, ' ').trim()

function summary(body) {
  const first = plain(body.split(/\n\s*\n/).find((p) => /^[A-Za-z`*[]/.test(p.trim())) ?? '')
  return first.length <= 160 ? first : first.slice(0, 157).replace(/\s+\S*$/, '') + '…'
}

rmSync(out, { recursive: true, force: true })
for (const page of pages) {
  const text = readFileSync(join(root, page), 'utf8')
  const title = text.match(/^# (.+)\n/)
  if (!title) throw new Error(`${page} doesn't start with its title`)
  const body = text.slice(title[0].length)
  const front = { title: plain(title[1]), description: summary(body), editUrl: `${repo}/edit/main/${page}` }
  const target = join(out, posix.relative('docs', page).replace(/README\.md$/, 'index.md').toLowerCase())
  mkdirSync(dirname(target), { recursive: true })
  writeFileSync(
    target,
    '---\n' + Object.entries(front).map(([k, v]) => `${k}: ${JSON.stringify(v)}\n`).join('') + '---\n' +
      outsideCode(body, (line) => line.replace(LINK, (all, code, link, title) => (code ? all : `](${rewrite(page, link)}${title})`))),
  )
}

function index(page) {
  const groups = []
  for (const line of readFileSync(join(root, page), 'utf8').split('\n')) {
    const heading = line.match(/^## (.+)/)
    if (heading) groups.push({ label: heading[1], items: [] })
    else if (/^- /.test(line))
      for (const [, label, link] of line.matchAll(/\[([^\]]+)\]\(([^)#]+\.md)\)/g)) {
        const file = posix.normalize(posix.join(posix.dirname(page), link))
        if (pages.includes(file)) groups.at(-1).items.push({ label: label[0].toUpperCase() + label.slice(1), slug: slug(file) })
      }
  }
  return groups.filter((g) => g.items.length)
}
writeFileSync(
  join(site, 'src/sidebar.json'),
  JSON.stringify(
    [
      { label: 'All documentation', slug: 'docs' },
      { label: 'User guide', items: [{ label: 'Guide contents', slug: 'docs/guide' }, ...index('docs/guide/README.md').map((g) => ({ ...g, collapsed: true }))] },
      ...index('docs/README.md').map((g) => ({ ...g, collapsed: true })),
    ],
    null,
    1,
  ),
)
console.log(`${pages.length} pages from docs/`)
