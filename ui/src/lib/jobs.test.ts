import { describe, expect, it } from 'vitest'
import { askedPasswords, canResume, passwordLabel, relaunchedJob, relaunchFormPath } from './jobs'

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

describe('relaunching with changes', () => {
  it('opens the launch form of the job\'s template', () => {
    const paths = {
      '/launch/job/7?job=job/12': { id: 12, type: 'job', unified_job_template: 7 },
      '/launch/workflow/7?job=workflow_job/12': { id: 12, type: 'workflow_job', unified_job_template: 7 },
      '/launch/job/7?job=workflow_job/12': { id: 12, type: 'workflow_job', unified_job_template: 7, is_sliced_job: true },
    }
    for (const [path, job] of Object.entries(paths)) {
      expect(relaunchFormPath(job)).toBe(path)
      expect(relaunchedJob(new URLSearchParams(path.split('?')[1]).get('job'))).toEqual({ type: job.type, id: 12 })
    }
  })
  it('needs a template that asks for something', () => {
    expect(relaunchFormPath({ id: 12, type: 'job', unified_job_template: null })).toBeNull()
    expect(relaunchFormPath({ id: 12, type: 'project_update', unified_job_template: 7 })).toBeNull()
  })
  it('ignores any other ?job=', () => {
    for (const bad of [null, '', '12', 'job/', 'job/x', 'ad_hoc_command/3', '../users/1']) expect(relaunchedJob(bad)).toBeNull()
  })
})
