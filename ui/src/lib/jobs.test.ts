import { describe, expect, it } from 'vitest'
import { askedPasswords, canResume, passwordLabel } from './jobs'

describe('launch passwords', () => {
  it('asks for the machine credential inputs set to ASK', () => {
    expect(askedPasswords({ username: 'u', password: 'ASK', become_password: 'ASK' })).toEqual(['ssh_password', 'become_password'])
    expect(askedPasswords({ ssh_key_unlock: 'ASK' })).toEqual(['ssh_key_unlock'])
    expect(askedPasswords({ password: '$encrypted$' })).toEqual([])
    expect(askedPasswords(null)).toEqual([])
  })
  it('names them', () => {
    expect(passwordLabel('ssh_password')).toBe('SSH password')
    expect(passwordLabel('vault_password.prod')).toBe('Vault password (prod)')
  })
})

describe('relaunching from where a workflow stopped', () => {
  it('is for workflow runs that did not succeed', () => {
    for (const status of ['failed', 'error', 'canceled'] as const) expect(canResume({ type: 'workflow_job', status })).toBe(true)
    for (const status of ['successful', 'running', 'pending'] as const) expect(canResume({ type: 'workflow_job', status })).toBe(false)
    expect(canResume({ type: 'job', status: 'failed' })).toBe(false)
    expect(canResume({ type: 'workflow_job', status: 'failed', is_sliced_job: true })).toBe(false)
  })
})
