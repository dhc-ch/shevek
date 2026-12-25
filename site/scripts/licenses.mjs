// Writes licenses.txt: the license texts of the packages whose fonts and scripts the site serves.
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const site = join(dirname(fileURLToPath(import.meta.url)), '..')
const served = {
  '@fontsource/schibsted-grotesk': 'LICENSE',
  '@fontsource/jetbrains-mono': 'LICENSE',
  '@astrojs/starlight': 'LICENSE',
  astro: 'LICENSE',
  'expressive-code': 'LICENSE',
  pagefind: 'LICENSE/LICENSE',
}
const read = (...path) => readFileSync(join(site, 'node_modules', ...path), 'utf8')
writeFileSync(
  join(site, 'public/licenses.txt'),
  Object.entries(served)
    .map(([name, license]) => `${name} ${JSON.parse(read(name, 'package.json')).version}\n\n${read(name, license).trim()}\n`)
    .join('\n' + '='.repeat(79) + '\n\n'),
)
