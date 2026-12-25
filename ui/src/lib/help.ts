// The help of each page: a page of the user guide (docs/guide), and
// optionally one of its headings.
import { parseMarkdown, plainText, slug, type Block } from './markdown'

export interface HelpRef {
  page: string
  anchor?: string
}

/** The guide's index. */
export const INDEX = 'README'

/** What the portal shows: its users have no use for the rest. */
export const PORTAL_PAGES = ['portal-request']

// By the start of the path; the longest start wins.
const HELP: Record<string, string> = {
  '/': 'find-your-way',
  '/help': INDEX,
  '/templates': 'job-templates',
  '/templates/workflow': 'workflows',
  '/templates/new/workflow': 'workflows',
  '/launch': 'launch',
  '/run': 'launch',
  '/jobs': 'follow-a-job',
  '/schedules': 'schedules',
  '/approvals': 'approvals',
  '/reports': 'reports',
  '/event-streams': 'events#receive-events',
  '/event-connectors': 'events',
  '/event-rules': 'events#write-a-rule',
  '/rulebooks': 'events',
  '/maintenance-windows': 'events#hold-back-during-maintenance',
  '/inventories': 'inventories',
  '/inventory-sources': 'inventories#import-hosts-from-a-source',
  '/hosts': 'inventories#look-at-one-host',
  '/drift': 'reports#hosts-that-differ-from-what-you-set',
  '/projects': 'projects',
  '/credentials': 'credentials',
  '/choice-sources': 'job-templates#take-the-choices-from-another-system',
  '/execution-environments': 'where-jobs-run',
  '/catalog-items': 'portal-publish',
  '/catalog-requests': 'portal-publish#follow-the-requests',
  '/deployments': 'portal-publish#follow-the-requests',
  '/catalog-quotas': 'portal-publish#follow-the-requests',
  '/collections': 'collections',
  '/collection-versions': 'collections',
  '/collection-namespaces': 'collections#publish-your-own',
  '/collection-approvals': 'collections#publish-your-own',
  '/collection-remotes': 'collections#mirror-public-collections',
  '/collection-signing-keys': 'collections#sign-collections',
  '/organizations': 'access',
  '/folders': 'find-your-way#folders',
  '/teams': 'access',
  '/users': 'access',
  '/roles': 'access#give-access',
  '/instances': 'where-jobs-run#instances',
  '/instance-groups': 'where-jobs-run#instance-groups',
  '/credential-types': 'credentials',
  '/host-metrics': 'reports#the-history-of-a-host',
  '/notifications': 'notifications',
  '/launch-policies': 'administer#restrict-launches-with-policies',
  '/gitops': 'administer#declare-objects-in-git',
  '/management-jobs': 'administer#keep-the-database-small',
  '/activity': 'administer#see-who-changed-what',
  '/settings': 'administer',
  '/api/docs': 'access#create-a-token',
  '/portal': 'portal-request',
  '/portal/deployments': 'portal-request#use-what-you-got',
  '/portal/approvals': 'portal-request#approve-a-request',
}

const ref = (s: string): HelpRef => {
  const [page, anchor] = s.split('#')
  return anchor ? { page, anchor } : { page }
}

/** The help of the page at a path, or null when it has none. */
export function helpFor(path: string): HelpRef | null {
  const parts = path.replace(/\/+$/, '').split('/')
  for (let n = parts.length; n > 1; n--) {
    const found = HELP[parts.slice(0, n).join('/')]
    if (found) return ref(found)
  }
  return parts.length === 1 ? ref(HELP['/']) : null
}

const DOCS = 'https://github.com/dhc-ch/shevek/blob/main/docs/'

/** Where a link of a guide page goes: in the guide, or on the web. */
export function guideLink(page: string, href: string): HelpRef | string {
  if (href.startsWith('#')) return { page, anchor: href.slice(1) }
  const own = href.match(/^([\w-]+)\.md(?:#(.+))?$/)
  if (own) return own[2] ? { page: own[1], anchor: own[2] } : { page: own[1] }
  return href.startsWith('../') ? DOCS + href.slice(3) : href
}

const blockText = (b: Block): string => {
  switch (b.t) {
    case 'heading':
    case 'para':
      return plainText(b.children)
    case 'code':
      return b.text
    case 'list':
      return b.items.flat().map(blockText).join(' ')
    case 'quote':
      return b.children.map(blockText).join(' ')
    case 'table':
      return [b.head, ...b.rows].flat().map(plainText).join(' ')
    default:
      return ''
  }
}

export interface Section extends HelpRef {
  title: string
  /** The title of its page, for a section below the first. */
  under?: string
  text: string
}

/** The guide cut at its headings, for the search. */
export function sections(guide: Record<string, string>): Section[] {
  const out: Section[] = []
  for (const [page, text] of Object.entries(guide)) {
    if (page === INDEX) continue
    let title = ''
    for (const b of parseMarkdown(text, true)) {
      if (b.t === 'heading') {
        const name = plainText(b.children)
        out.push(b.level === 1 ? { page, title: name, text: '' } : { page, anchor: slug(name), title: name, under: title, text: '' })
        if (b.level === 1) title = name
      } else if (out.length) out[out.length - 1].text += ' ' + blockText(b)
    }
  }
  return out
}

/** The sections with every word of the query, those with it in the title first. */
export function searchGuide(all: Section[], query: string): Section[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) return []
  const score = (s: Section) => {
    const title = s.title.toLowerCase()
    const rest = `${s.under ?? ''} ${s.text}`.toLowerCase()
    let n = 0
    for (const w of words) {
      if (title.includes(w)) n += 3
      else if (rest.includes(w)) n += 1
      else return 0
    }
    return n
  }
  return all
    .map((s) => ({ s, n: score(s) }))
    .filter((x) => x.n > 0)
    .sort((a, b) => b.n - a.n)
    .slice(0, 12)
    .map((x) => x.s)
}
