// Takes the picture that shared links show (public/card.png) from the built home page. Run it when the top of the page changes.
import { join } from 'node:path'
import { launch, serve, site } from './serve.mjs'

const { address, stop } = await serve()
const browser = await launch()
const page = await browser.newPage({ viewport: { width: 1200, height: 630 }, colorScheme: 'light' })
await page.goto(address, { waitUntil: 'networkidle' })
await page.screenshot({ path: join(site, 'public/card.png') })
await browser.close()
stop()
