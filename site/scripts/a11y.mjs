// Runs axe on the built site's pages, light and dark, on a desktop and a phone. It also fails on a page
// that scrolls sideways, logs an error or leaves a picture out.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { launch, serve, site } from './serve.mjs'

const axe = readFileSync(join(site, 'node_modules/axe-core/axe.min.js'), 'utf8')
const { address, stop } = await serve()
const pages = ['', 'awx/', 'from-awx/', 'portal/', 'events/', 'collections/', 'impressum/', 'docs/', 'docs/install/', 'docs/guide/first-job/']
const browser = await launch()
let failed = 0
const check = async (path, colorScheme, viewport) => {
  const page = await (await browser.newContext({ colorScheme, viewport, reducedMotion: 'reduce' })).newPage()
  const problems = []
  page.on('pageerror', (e) => problems.push(`error: ${e.message}`))
  page.on('requestfailed', (r) => problems.push(`failed: ${r.url()}`))
  await page.goto(address + path, { waitUntil: 'networkidle' })
  // The code blocks that scroll get their keyboard access from a script, just after the page loads.
  await page.waitForFunction(() => [...document.querySelectorAll('.expressive-code pre')].every((pre) => pre.scrollWidth <= pre.clientWidth || pre.tabIndex === 0), null, { timeout: 5000 }).catch(() => {})
  await page.evaluate(axe)
  // Starlight's own, on its search button and its code blocks.
  const rules = path.startsWith('docs/') ? { 'label-content-name-mismatch': { enabled: false }, 'landmark-unique': { enabled: false } } : {}
  const { violations } = await page.evaluate((rules) => window.axe.run(document, { rules, runOnly: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'] }), rules)
  for (const v of violations) problems.push(`${v.id} (${v.impact}): ${v.help}\n    ` + v.nodes.slice(0, 3).map((n) => `${n.target.join(' ')}: ${n.any[0]?.message ?? n.failureSummary}`).join('\n    '))
  const pictures = page.locator('main img')
  for (let i = 0; i < (await pictures.count()); i++) {
    const picture = pictures.nth(i)
    await picture.scrollIntoViewIfNeeded()
    const loaded = await picture.evaluate((img) => new Promise((done) => (img.complete ? done(true) : ((img.onload = () => done(true)), setTimeout(done, 5000, false)))))
    if (!loaded || !(await picture.evaluate((img) => img.naturalWidth > 0 && img.clientHeight > 0))) problems.push(`picture not shown: ${await picture.getAttribute('alt')}`)
  }
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  if (wide > 0) problems.push(`scrolls sideways by ${wide} px`)
  if (process.env.SITE_SHOTS) await page.screenshot({ path: join(process.env.SITE_SHOTS, `${path.replaceAll('/', '-') || 'home-'}${colorScheme}-${viewport.width}.png`), fullPage: true })
  await page.context().close()
  failed += problems.length
  console.log(`${problems.length ? 'FAIL' : 'ok  '} /${path} ${colorScheme} ${viewport.width}`, problems.map((p) => '\n  ' + p).join(''))
}
await Promise.all(
  [
    ['light', { width: 1360, height: 850 }],
    ['dark', { width: 1360, height: 850 }],
    ['light', { width: 390, height: 844 }],
    ['dark', { width: 390, height: 844 }],
  ].map(async ([scheme, viewport]) => {
    for (const path of pages) await check(path, scheme, viewport)
  }),
)
await browser.close()
stop()
process.exit(failed ? 1 : 0)
