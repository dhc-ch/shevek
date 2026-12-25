// Takes the site's pictures, on a new install with the demo content:
//
//   scripts/seed-demo.py --jobs      # on a new install, started with SHEVEK_NODE_NAME=shevek-1
//   SITE_BROWSER=/path/to/chrome SHEVEK_PASSWORD=... node scripts/shots.mjs http://localhost:8052
import { join } from 'node:path'
import { launch, site } from './serve.mjs'

const base = process.argv[2] ?? 'http://localhost:8052'
const password = process.env.SHEVEK_PASSWORD ?? 'admin'
const out = join(site, 'src/assets')
const headers = { Authorization: 'Basic ' + Buffer.from(`admin:${password}`).toString('base64') }
const id = async (path) => (await (await fetch(`${base}/api/v2/${path}`, { headers })).json()).results[0].id

const browser = await launch()

async function as(user, secret, shots) {
  const context = await browser.newContext({ locale: 'en-US', colorScheme: 'light', timezoneId: 'Europe/Zurich', viewport: { width: 1160, height: 760 }, deviceScaleFactor: 1.5 })
  const page = await context.newPage()
  page.setDefaultTimeout(8000)
  await page.goto(base + '/')
  await page.fill('input:not([type=password])', user)
  await page.fill('input[type=password]', secret)
  await page.press('input[type=password]', 'Enter')
  await page.waitForSelector('input[type=password]', { state: 'detached' })
  for (const [name, path, { width = 1160, clip, before } = {}] of shots) {
    await page.setViewportSize({ width, height: 960 })
    await page.goto(base + path)
    await page.waitForLoadState('networkidle')
    await before?.(page)
    await page.waitForTimeout(700)
    await page.screenshot({ path: join(out, name + '.png'), clip })
    console.log(name)
  }
  await context.close()
}

const item = await id('catalog_items/?name=PostgreSQL database')
await Promise.all([
  as('priya', 'demo', [
    ['portal', '/portal', { clip: { x: 0, y: 0, width: 1160, height: 760 } }],
    ['request', `/portal/items/${item}`, { clip: { x: 0, y: 60, width: 1160, height: 730 }, before: (p) => p.getByText('prod', { exact: true }).click() }],
    ['deployment', `/portal/deployments/${await id('deployments/')}`, { clip: { x: 0, y: 60, width: 1160, height: 730 } }],
  ]),
  as('lena', 'demo', [['approval', '/portal/approvals', { clip: { x: 0, y: 60, width: 1160, height: 730 } }]]),
  as('admin', password, [
    ['event-rule', `/event-rules/${await id('event_rules/')}`, { width: 1240, clip: { x: 200, y: 52, width: 1040, height: 600 } }],
    ['workflow', `/templates/workflow/${await id('workflow_job_templates/')}/visualizer`, {
      width: 1240,
      clip: { x: 200, y: 180, width: 1040, height: 600 },
      before: (p) => p.locator('main').getByText('checkout-api · rolling de').first().click(),
    }],
  ]),
])
await browser.close()
