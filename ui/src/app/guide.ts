// The user guide (docs/guide), built into the UI. Loaded when the help is
// first opened.
import { sections } from '../lib/help'

const texts = import.meta.glob<string>('../../../docs/guide/*.md', { query: '?raw', import: 'default', eager: true })
const pictures = import.meta.glob<string>('../../../docs/guide/images/*.png', { query: '?url', import: 'default', eager: true })

const byName = (files: Record<string, string>) => Object.fromEntries(Object.entries(files).map(([path, v]) => [path.split('/').pop()!.replace(/\.md$/, ''), v]))

export const guide: Record<string, string> = byName(texts)
export const images: Record<string, string> = byName(pictures)
export const guideSections = sections(guide)
