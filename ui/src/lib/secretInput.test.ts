import { describe, expect, it } from 'vitest'
import { secretInputProps } from './secretInput'

const sources = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

describe('secret inputs', () => {
  it('are masked text fields, which browsers do not fill', () => {
    expect(secretInputProps(true)).toMatchObject({ type: 'text', autoComplete: 'off', spellCheck: false, style: { WebkitTextSecurity: 'disc' } })
  })
  it('stay password fields where text cannot be masked', () => {
    expect(secretInputProps(false)).toMatchObject({ type: 'password', autoComplete: 'new-password' })
  })
  it('leave the only <input type="password"> to the sign-in page', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(50)
    const withPassword = Object.entries(sources).filter(([, text]) => /<input\b(?:(?!\/>)[\s\S])*?type=(?:"password"|\{[^}]*'password')/.test(text))
    expect(withPassword.map(([file]) => file)).toEqual(['../pages/Login.tsx'])
  })
})
