import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test } from 'vitest'
import fr from './locales/fr.json'

const guide = join(__dirname, '../../docs/guide')

// Bold text that isn't a label: keys, and the names of the server's credential types and roles.
const notLabels = new Set(['a', 'd', 'j', 'k', 'l', 'r', 'x', '/', 'ctrl+k', 'vault', 'token event stream', 'catalogitem requester'])

const fold = (s: string) => s.replace(/[’]/g, "'").replace(/[.,:…]+$/, '').trim().toLowerCase()

/** A label of the UI, whose {placeholders} stand for any text. */
const patterns = Object.keys(fr).map((k) => {
  const key = fold(k.replace(/^#one /, ''))
  return key.includes('{') ? new RegExp('^' + key.split(/\{\w+\}/).map((p) => p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('.+') + '$') : key
})
const plain = new Set(patterns.filter((p): p is string => typeof p === 'string'))
const templates = patterns.filter((p): p is RegExp => p instanceof RegExp && p.source.replace(/[^a-z]/g, '').length > 3)

test('the guide names labels that the UI has', () => {
  const unknown: string[] = []
  for (const file of readdirSync(guide).filter((f) => f.endsWith('.md'))) {
    const text = readFileSync(join(guide, file), 'utf8').replace(/```[\s\S]*?```/g, '')
    for (const [, bold] of text.matchAll(/\*\*([^*]+)\*\*/g)) {
      const label = fold(bold.replace(/\s+/g, ' '))
      if (!notLabels.has(label) && !plain.has(label) && !templates.some((p) => p.test(label))) unknown.push(`${file}: ${bold.replace(/\s+/g, ' ')}`)
    }
  }
  expect(unknown).toEqual([])
})
