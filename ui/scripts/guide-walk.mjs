// Follows the user guide (docs/guide) in a browser, on a new install with the demo content, and takes
// its pictures. It fails on a step that the UI no longer has.
//
//   scripts/seed-demo.py --jobs      # on a new install, started with SHEVEK_NODE_NAME=shevek-1
//   npm install --no-save playwright-core@1.66.1
//   GUIDE_BROWSER=/path/to/chrome GUIDE_PASSWORD=... node scripts/guide-walk.mjs http://localhost:8052
import { mkdirSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'

const base = process.argv[2] ?? 'http://localhost:8052'
const user = process.env.GUIDE_USER ?? 'admin'
const password = process.env.GUIDE_PASSWORD ?? 'admin'
const images = process.env.GUIDE_IMAGES ?? join(dirname(fileURLToPath(import.meta.url)), '../../docs/guide/images')
mkdirSync(images, { recursive: true })
const only = process.env.GUIDE_ONLY?.split(',')

const api = async (path, method = 'GET', body) => {
  const r = await fetch(`${base}/api/v2/${path}`, {
    method,
    headers: { Authorization: 'Basic ' + Buffer.from(`${user}:${password}`).toString('base64'), 'Content-Type': 'application/json' },
    body: body && JSON.stringify(body),
  })
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`)
  return r.status === 204 ? null : r.json()
}
const id = async (path) => (await api(path)).results[0].id

const browser = await chromium.launch({ executablePath: process.env.GUIDE_BROWSER, args: ['--no-sandbox'] })
const context = await browser.newContext({ locale: 'en-US', colorScheme: 'light', viewport: { width: 1280, height: 800 }, timezoneId: 'Europe/Zurich' })
context.setDefaultTimeout(8000)

const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
/** The page, with the guide's verbs. They act in the dialog when one is open. */
const on = (page) => {
  const root = async () => {
    const dialog = page.getByRole('dialog').filter({ visible: true }).last()
    return (await dialog.count()) ? dialog : page
  }
  const field = async (label) => {
    const at = await root()
    return (at === page ? page.locator('main') : at).getByLabel(new RegExp('^' + esc(label) + '\\s*(·|$)')).first()
  }
  return {
  page,
  open: async (path) => {
    await page.goto(base + path)
    await page.waitForLoadState('networkidle')
  },
  press: async (name, exact = true) => {
    const at = await root()
    await at.getByRole('button', { name, exact }).or(at.getByRole('link', { name, exact })).filter({ visible: true }).first().click()
  },
  menu: (name) => page.locator('.menu-list').getByText(name, { exact: true }).click(),
  tab: (name) => page.locator('main').getByRole('tab', { name }).or(page.locator('main').getByRole('link', { name: new RegExp('^' + esc(name)) })).first().click(),
  fill: async (label, value) => (await field(label)).fill(value),
  select: async (label, option) => (await field(label)).selectOption({ label: option }),
  choose: async (label) => {
    const at = await root()
    await (at === page ? page.locator('main') : at).getByText(label, { exact: true }).first().click()
  },
  pick: async (label, value) => {
    const box = await field(label)
    await box.click()
    await box.fill(value)
    await page.getByRole('option', { name: value }).first().click()
  },
  see: (text) => page.getByText(text).filter({ visible: true }).first().waitFor({ timeout: 25000 }),
  shot: async (name) => {
    await page.waitForLoadState('networkidle').catch(() => {})
    await page.waitForTimeout(400)
    // A server started from a temporary folder prints that folder in its jobs' errors.
    await page.evaluate(() => {
      const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
      while (texts.nextNode()) {
        const n = texts.currentNode
        const shown = n.data.replace(/\/\S*\/jobs\/(?=\d+\/)/g, '/var/lib/shevek/jobs/')
        if (shown !== n.data) n.data = shown
      }
    })
    await page.screenshot({ path: join(images, name + '.png') })
  },
  }
}

const org = 'Acme Infrastructure'
const steps = {
  'first-job': async (g) => {
    const repo = (await api('projects/?name=acme-playbooks')).results[0].scm_url
    await g.open('/organizations')
    await g.press('New organization')
    await g.fill('Name', 'Demo')
    await g.press('Create organization')
    await g.see('Host limit')
    await g.open('/projects/new')
    await g.fill('Name', 'Samples')
    await g.pick('Organization', 'Demo')
    await g.fill('Repository URL', repo)
    await g.press('Create project')
    await g.see('tests/smoke.yml')
    await g.open('/inventories')
    await g.press('New inventory')
    await g.menu('Inventory')
    await g.fill('Name', 'Local')
    await g.pick('Organization', 'Demo')
    await g.fill('Variables', 'ansible_connection: local\nansible_python_interpreter: "{{ ansible_playbook_python }}"')
    await g.press('Create inventory')
    await g.see('Used by')
    await g.tab('Hosts')
    await g.press('Add host')
    await g.fill('Name', 'localhost')
    await g.press('Add host')
    await g.see('localhost')
    await g.open('/templates')
    await g.press('New template')
    await g.menu('Job template')
    await g.fill('Name', 'Hello')
    await g.pick('Project', 'Samples')
    await g.select('Playbook', 'tests/smoke.yml')
    await g.pick('Inventory', 'Local')
    await g.press('Create job template')
    await g.press('Launch')
    await g.press('Launch on 1 host')
    await g.see('Successful')
  },
  now: async (g) => {
    await g.open('/')
    await g.see('Needs attention')
    await g.shot('now')
  },
  help: async (g) => {
    await g.open('/templates')
    await g.press('Help')
    await g.see('Create a job template')
    await g.shot('help')
    await g.press('All topics')
    await g.press('This page')
    await g.see('Create a job template')
  },
  launch: async (g) => {
    await g.open('/templates/job/' + (await id('job_templates/?name__contains=rolling')))
    await g.press('Launch')
    await g.see('What will happen')
    await g.shot('launch')
  },
  failure: async (g) => {
    await g.open('/jobs/job/' + (await id('jobs/?status=failed&order_by=-id')))
    await g.see('What changed since')
    await g.shot('failed-job')
    await g.tab('Changes')
    await g.see('Compare with')
  },
  schedule: async (g) => {
    await g.open('/schedules')
    await g.press('New schedule')
    await g.pick('Runs', 'monthly patching · EU')
    await g.fill('Name', 'First Monday patching')
    await g.choose('Monthly')
    await g.see('Next runs')
    await g.shot('schedule')
    await g.press('Create schedule')
    await g.see('First Monday patching')
  },
  approval: async (g) => {
    await g.open('/approvals')
    await g.see('Release manager sign-off')
    await g.shot('approvals')
    const step = g.page.locator('main').locator('tr, li, [role=row]').filter({ hasText: 'Release manager sign-off' }).first()
    await step.getByRole('button', { name: 'Approve', exact: true }).click()
    await g.see('Comment')
    await g.press('Approve')
    await step.getByRole('button', { name: 'Approve', exact: true }).waitFor({ state: 'hidden' })
  },
  credential: async (g) => {
    await g.open('/credentials/new')
    await g.fill('Name', 'Web servers')
    await g.pick('Type', 'Machine')
    await g.fill('Username', 'deploy')
    await g.press('Create credential')
    await g.tab('Access')
    await g.press('Grant access')
    await g.see('Role')
  },
  survey: async (g) => {
    await g.open('/templates/job/' + (await id('job_templates/?name__contains=staging deploy')) + '/survey')
    await g.press('Add the first question')
    await g.fill('Question', 'Version')
    await g.fill('Answer variable', 'app_version')
    await g.fill('Default', 'v2.14.3')
    await g.press('Add question')
    await g.press('Save survey')
    await g.see('Survey saved')
    await g.shot('survey')
  },
  workflow: async (g) => {
    await g.open('/templates')
    await g.press('New template')
    await g.menu('Workflow template')
    await g.fill('Name', 'Patch and check')
    await g.pick('Organization', org)
    await g.press('Create workflow template')
    await g.tab('Visualizer')
    await g.press('Add the first step')
    await g.pick('Runs', 'monthly patching · EU')
    await g.press('Add step')
    await g.see('Save step')
    await g.open(`/templates/workflow/${await id('workflow_job_templates/?name=checkout release train')}/visualizer`)
    await g.see('Release manager sign-off')
    await g.page.locator('main').getByText('Release manager sign-off').first().click()
    await g.shot('workflow')
  },
  notification: async (g) => {
    await g.open('/notifications/new')
    await g.fill('Name', 'Ops hook')
    await g.pick('Organization', org)
    await g.select('Type', 'Webhook')
    await g.fill('URL', 'http://127.0.0.1:9/hook')
    await g.press('Create notification')
    await g.see('Send test')
    await g.open(`/templates/job/${await id('job_templates/?name__contains=rolling')}/notifications`)
    await g.see('First failure')
  },
  token: async (g) => {
    await g.open('/')
    await g.press('Account: ', false)
    await g.menu('Profile and tokens')
    await g.tab('Tokens')
    await g.press('New token')
    await g.fill('Description', 'Guide')
    await g.press('Create token')
    await g.see('Copy the token now')
  },
  events: async (g) => {
    const o = await id('organizations/?name=' + org)
    const type = await id('credential_types/?name=Token Event Stream')
    await api('credentials/', 'POST', { name: 'Alerts token', organization: o, credential_type: type, inputs: { token: 'guide-token' } })
    await g.open('/event-streams')
    await g.press('New stream')
    await g.fill('Name', 'Alerts')
    await g.pick('Organization', org)
    await g.select('Sender', 'Generic JSON').catch(() => g.press('Generic JSON'))
    await g.pick('Credential', 'Alerts token')
    await g.page.getByLabel(/^Keep and show the events/).check()
    await g.press('Create stream')
    await g.see('Set up a sender')
    const stream = (await api('event_streams/?name=Alerts')).results[0]
    await fetch(`${base}/api/v2/event_streams/${stream.uuid ?? stream.receiver_url.match(/event_streams\/([^/]+)\//)[1]}/post/`, {
      method: 'POST',
      headers: { Authorization: 'Bearer guide-token', 'Content-Type': 'application/json' },
      body: JSON.stringify({ alert: 'DiskFull', severity: 'critical', host: 'pg-eu-01' }),
    })
    await g.open(`/event-streams/${stream.id}`)
    await g.open(`/event-streams/${stream.id}/events/1`)
    await g.press('Write a rule')
    await g.fill('Name', 'Clean a full disk')
    await g.page.getByLabel(/^Filter/).first().fill('event.data.severity == "critical"')
    await g.see('On the latest events')
    await g.page.waitForTimeout(1500)
    await g.shot('event-rule')
  },
  portal: async (g) => {
    await g.open('/templates/job/' + (await id('job_templates/?name__contains=scale out')))
    await g.press('Publish to the portal')
    await g.fill('Name', 'More checkout workers')
    await g.fill('Category', 'Capacity')
    await g.press('Publish')
    await g.see('Open in the portal')
    await g.open('/portal')
    await g.see('More checkout workers')
    await g.shot('portal')
    await g.page.getByText('More checkout workers').first().click()
    await g.press('Send the request')
    await g.see('Request ')
  },
  access: async (g) => {
    await g.open('/users')
    await g.press('New user')
    await g.fill('Username', 'ada')
    const made = crypto.randomUUID()
    await g.fill('Password', made)
    await g.fill('Confirm password', made)
    await g.pick('Organization', org)
    await g.press('Create user')
    await g.see('Roles')
    await g.open('/teams')
    await g.press('New team')
    await g.fill('Name', 'Web team')
    await g.pick('Organization', org)
    await g.press('Create team')
    await g.press('Add members')
    await g.open(`/templates/job/${await id('job_templates/?name__contains=scale out')}/access`)
    await g.press('Grant access')
    await g.see('Execute')
  },
  hosts: async (g) => {
    await g.open(`/inventories/${await id('inventories/?name__contains=staging')}`)
    await g.tab('Groups')
    await g.tab('Sources')
    await g.press('New source')
    await g.see('Update on launch')
    await g.see('Overwrite hosts and groups')
    await g.open(`/inventories/${await id('inventories/?name__contains=staging')}/hosts`)
    await g.page.locator('main tbody input[type=checkbox]').first().check()
    await g.press('Run command', false)
    await g.see('Module')
  },
  collections: async (g) => {
    await g.open('/collection-namespaces')
    await g.press('New namespace')
    await g.fill('Name', 'acme')
    await g.open('/collection-remotes')
    await g.press('New remote')
    await g.fill('Name', 'Public Galaxy')
    await g.see('Create remote')
  },
  'where jobs run': async (g) => {
    await g.open('/execution-environments')
    await g.press('New environment')
    await g.fill('Name', 'Network tools')
    await g.see('Create')
    await g.open('/instances')
    await g.press('Add execution node')
    await g.fill('Hostname', 'edge-01')
    await g.press('Add and issue token')
    await g.see('token')
    await g.open('/instances')
    await g.press('New instance group')
    await g.see('Container group')
  },
  administer: async (g) => {
    await g.open('/launch-policies')
    await g.press('New policy')
    await g.fill('Name', 'No production at night')
    await g.see('Shadow')
    await g.see('Backtest')
    await g.open('/management-jobs')
    await g.see('Cleanup Job Details')
    await g.open('/gitops')
    await g.open('/activity')
    await g.open('/settings')
    await g.see('System')
    await g.open('/settings/system')
    await g.see('MCP')
  },
  'maintenance and drift': async (g) => {
    await g.open('/maintenance-windows')
    await g.press('New window')
    await g.page.locator('main option', { hasText: 'Change freeze' }).waitFor({ state: 'attached' })
    await g.open('/drift')
    await g.see('Drift')
  },
  reports: async (g) => {
    await g.open('/reports')
    await g.see('Success rate')
    await g.shot('reports')
  },
  'operator view': async (g) => {
    await g.open('/')
    await g.press('Account: ', false)
    await g.menu('Operator view')
    await g.see('What do you want to do?')
  },
}

const signIn = await context.newPage()
await signIn.goto(base)
await signIn.fill('input:not([type=password])', user)
await signIn.fill('input[type=password]', password)
await signIn.press('input[type=password]', 'Enter')
await signIn.waitForSelector('input[type=password]', { state: 'detached' })

let failed = 0
const walk = async (name) => {
  const page = await context.newPage()
  try {
    await steps[name](on(page))
    console.log('ok   ' + name)
  } catch (e) {
    failed++
    console.log(`FAIL ${name}: ${e.message.split('\n').slice(0, 3).join(' ')}\n     at ${page.url()} (${e.stack.match(/guide-walk\.mjs:\d+/g)?.slice(0, 3).join(' ')})`)
    if (process.env.GUIDE_DEBUG) await page.screenshot({ path: join(process.env.GUIDE_DEBUG, name + '.png') })
  }
  await page.close()
}
// The first pictures show the demo content as it is; the other steps add to it.
const names = Object.keys(steps).filter((n) => !only || only.includes(n))
const pictures = names.filter((n) => ['now', 'reports', 'launch', 'failure'].includes(n))
await Promise.all(pictures.map(walk))
await Promise.all(names.filter((n) => !pictures.includes(n)).map(walk))
await browser.close()
process.exit(failed ? 1 : 0)
