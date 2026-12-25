import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { guideLink, helpFor, PORTAL_PAGES, searchGuide, sections } from './help'

const root = join(__dirname, '../../..')
const dir = join(root, 'docs/guide')
const guide = Object.fromEntries(readdirSync(dir).filter((f) => f.endsWith('.md')).map((f) => [f.slice(0, -3), readFileSync(join(dir, f), 'utf8')]))
const all = sections(guide)
const exists = (r: { page: string; anchor?: string }) => r.page in guide && (!r.anchor || all.some((s) => s.page === r.page && s.anchor === r.anchor))

// Tabs of an inventory, a template and others: their routes are inside the page's.
const tabs = ['/groups', '/sources', '/sources/:sourceId/schedules', '/policies', '/access']

/** The paths of the UI's pages, from the routes' source: the first part, and what follows it in the portal. */
function paths(): string[] {
  const out: string[] = []
  const pages = join(root, 'ui/src/pages')
  const files = readdirSync(pages, { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => join(pages, d.name, 'index.tsx'))
  for (const f of [join(root, 'ui/src/App.tsx'), ...files]) {
    const base = f.includes('/portal/') ? '/portal/' : '/'
    for (const [, p] of readFileSync(f, 'utf8').matchAll(/<Route\s+path="([^"*]+)[^"]*"/g)) out.push(p === 'portal' ? '/portal' : base + p.replace(/\?$/, ''))
  }
  return out.filter((p) => !tabs.includes(p))
}

describe('help', () => {
  it('is there for each page of the UI, and names pages that exist', () => {
    const found = paths()
    expect(found.length).toBeGreaterThan(80)
    expect(found.filter((p) => !helpFor(p))).toEqual([])
    expect(['/', ...found].filter((p) => !exists(helpFor(p)!))).toEqual([])
  })
  it('has none for an unknown page', () => {
    expect(helpFor('/no-such-page')).toBeNull()
  })
  it('takes the longest start of the path', () => {
    expect(helpFor('/templates/job/4/survey')).toEqual({ page: 'job-templates' })
    expect(helpFor('/templates/workflow/4/visualizer')).toEqual({ page: 'workflows' })
  })
  it('keeps the portal to its own pages', () => {
    expect(paths().filter((p) => p.startsWith('/portal')).map((p) => helpFor(p)!.page).filter((p) => !PORTAL_PAGES.includes(p))).toEqual([])
  })
  it('follows links in the guide, and sends the others to the web', () => {
    expect(guideLink('launch', 'schedules.md#pause-a-schedule')).toEqual({ page: 'schedules', anchor: 'pause-a-schedule' })
    expect(guideLink('launch', '#limit-the-hosts')).toEqual({ page: 'launch', anchor: 'limit-the-hosts' })
    expect(guideLink('launch', '../portal.md#freezes')).toBe('https://github.com/dhc-ch/shevek/blob/main/docs/portal.md#freezes')
    expect(guideLink('launch', 'https://example.com/')).toBe('https://example.com/')
  })
  it('finds sections by their words, titles first', () => {
    expect(searchGuide(all, 'survey')[0].title.toLowerCase()).toContain('survey')
    expect(searchGuide(all, 'permission denied').map((s) => s.page)).toContain('troubleshooting')
    expect(searchGuide(all, 'zzz')).toEqual([])
    expect(searchGuide(all, '  ')).toEqual([])
  })
})
