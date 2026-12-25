import { describe, expect, it } from 'vitest'
import { pressing } from './hotkeys'

const key = (k: string, inside: boolean) => ({ key: k, target: { closest: () => (inside ? {} : null) } }) as unknown as KeyboardEvent

describe('pressing', () => {
  it('leaves Enter and Space to the button or link with the focus', () => {
    expect(pressing(key('Enter', true))).toBe(true)
    expect(pressing(key(' ', true))).toBe(true)
    expect(pressing(key('Enter', false))).toBe(false)
    expect(pressing(key('j', true))).toBe(false)
  })
})
