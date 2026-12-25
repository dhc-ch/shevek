// Writes dist/third-party-licenses.txt: the license texts of the packages that
// the built UI may contain. Fails on a license that is not allowed.
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'

const allowed = new Set(['Apache-2.0', 'BSD-2-Clause', 'BSD-3-Clause', 'ISC', 'MIT', 'OFL-1.1'])
const lock = JSON.parse(readFileSync('package-lock.json', 'utf8'))
const problems = []
const sections = []

for (const [dir, pkg] of Object.entries(lock.packages)) {
  if (!dir || pkg.dev || pkg.devOptional) continue
  const name = `${dir.split('node_modules/').pop()} ${pkg.version}`
  if (!allowed.has(pkg.license)) {
    problems.push(`${name}: its license, ${pkg.license ?? 'not declared'}, is not allowed`)
    continue
  }
  const files = readdirSync(dir).filter((f) => /^(licen[cs]e|notice|copying)|\.LICENSE\.txt$/i.test(f)).sort()
  if (!files.some((f) => /licen[cs]e|copying/i.test(f))) problems.push(`${name}: no license file`)
  sections.push([`${name} (${pkg.license})`, ...files.map((f) => readFileSync(`${dir}/${f}`, 'utf8').trim())].join('\n\n'))
}

if (problems.length) {
  console.error(problems.join('\n'))
  process.exit(1)
}
writeFileSync('dist/third-party-licenses.txt', sections.join(`\n\n${'='.repeat(78)}\n\n`) + '\n')
console.log(`licenses of ${sections.length} packages written`)
