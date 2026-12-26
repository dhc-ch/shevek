import { describe, expect, it } from 'vitest'
import type { JobEvent } from '../../api/types'
import { hasResult, search, taskResult } from './result'

function ev(event: string, data: Record<string, unknown>, fields: Partial<JobEvent> = {}): JobEvent {
  return { event, host_name: 'web1', host: 11, task: 'Check', play: 'site', changed: false, failed: false, stdout: '', event_data: data, ...fields } as JobEvent
}

describe('hasResult', () => {
  it('is true for the results of tasks and of loop items on a host', () => {
    for (const e of ['runner_on_ok', 'runner_on_failed', 'runner_on_skipped', 'runner_on_unreachable', 'runner_item_on_ok', 'runner_item_on_failed', 'runner_item_on_skipped', 'runner_retry']) expect(hasResult(ev(e, {})), e).toBe(true)
  })
  it('is false for headers, the recap, diffs and events without a host', () => {
    for (const e of ['playbook_on_play_start', 'playbook_on_task_start', 'playbook_on_stats', 'runner_on_start', 'runner_on_file_diff', 'verbose']) expect(hasResult(ev(e, {})), e).toBe(false)
    expect(hasResult(ev('runner_on_ok', {}, { host_name: '' }))).toBe(false)
  })
})

describe('taskResult', () => {
  it('gives the facts of a Gathering Facts task', () => {
    const res = { ansible_facts: { ansible_architecture: 'x86_64' }, changed: false, _ansible_no_log: false }
    expect(taskResult(ev('runner_on_ok', { res, task_action: 'gather_facts' }))).toMatchObject({ state: 'ok', module: 'gather_facts', data: res, stdout: '', stderr: '', hidden: false })
  })

  it('gives the whole answer of uri', () => {
    const res = { status: 200, content: '{"hello":"shevek"}', content_type: 'application/json', json: { hello: 'shevek' }, msg: 'OK (19 bytes)', changed: false }
    expect(taskResult(ev('runner_on_ok', { res, task_action: 'uri', resolved_action: 'ansible.builtin.uri' }))).toMatchObject({ module: 'ansible.builtin.uri', message: 'OK (19 bytes)', data: res })
  })

  it('gives the output, the command and the times of curl', () => {
    const r = taskResult(
      ev(
        'runner_on_ok',
        { res: { changed: true, stdout: '{"hello":"shevek"}', stderr: '', rc: 0, cmd: ['curl', '-s', 'http://127.0.0.1/a.json'], msg: '' }, task_path: '/runner/project/site.yml:7', start: '2026-12-26T19:34:44Z', end: '2026-12-26T19:34:45Z', duration: 0.25 },
        { changed: true },
      ),
    )
    expect(r).toMatchObject({ host: 'web1', hostId: 11, state: 'changed', stdout: '{"hello":"shevek"}', stderr: '', command: 'curl -s http://127.0.0.1/a.json', path: 'site.yml:7', secs: 0.25, start: '2026-12-26T19:34:44Z' })
  })

  it('gives a failure its message and its error output, and says when the play went on', () => {
    const res = { rc: 2, stdout: 'out', stderr: 'err', msg: 'non-zero return code' }
    expect(taskResult(ev('runner_on_failed', { res }))).toMatchObject({ state: 'failed', ignored: false, message: 'non-zero return code', stdout: 'out', stderr: 'err' })
    expect(taskResult(ev('runner_on_failed', { res, ignore_errors: true }))).toMatchObject({ state: 'ok', ignored: true })
    expect(taskResult(ev('runner_retry', { res }))).toMatchObject({ state: 'failed', retried: true })
  })

  it('gives what a module printed when it crashed', () => {
    expect(taskResult(ev('runner_on_failed', { res: { msg: 'MODULE FAILURE', module_stdout: '', module_stderr: 'Traceback' } }))).toMatchObject({ stdout: '', stderr: 'Traceback' })
  })

  it('names the item in a loop', () => {
    expect(taskResult(ev('runner_item_on_ok', { res: { item: 0, _ansible_item_label: 0 } })).item).toBe('0')
    expect(taskResult(ev('runner_item_on_failed', { res: { item: { name: 'nginx', password: 'x' }, _ansible_item_label: 'nginx' } })).item).toBe('nginx')
    expect(taskResult(ev('runner_on_ok', { res: { results: [] } })).item).toBeUndefined()
  })

  it('gives the reason of an unreachable host', () => {
    expect(taskResult(ev('runner_on_unreachable', { res: { unreachable: true, msg: 'Failed to connect to the host via ssh', changed: false } }))).toMatchObject({ state: 'unreachable', message: 'Failed to connect to the host via ssh' })
  })

  it('has no data for a skipped task without a result', () => {
    const r = taskResult(ev('runner_on_skipped', {}))
    expect(r).toMatchObject({ state: 'skipped', hidden: false, diffs: [] })
    expect(r.data).toBeUndefined()
  })

  it('says that no_log hides the result', () => {
    const r = taskResult(ev('runner_on_ok', { res: { censored: "the output has been hidden due to the fact that 'no_log: true' was specified for this result" } }))
    expect(r).toMatchObject({ hidden: true, stdout: '', stderr: '' })
    expect(r.data).toBeUndefined()
    expect(taskResult(ev('runner_on_ok', { res: { _ansible_no_log: true, stdout: 'x' } }))).toMatchObject({ hidden: true, stdout: '' })
  })

  it('gives the changes of a task in diff mode', () => {
    expect(taskResult(ev('runner_on_ok', { res: { diff: [{ before: 'a\n', after: 'b\n', after_header: '/etc/motd' }] } })).diffs).toHaveLength(1)
  })
})

describe('search', () => {
  const facts = { ansible_facts: { ansible_architecture: 'x86_64', ansible_eth0: { active: true, ipv4: { address: '10.0.0.5' } }, ansible_dns: { nameservers: ['1.1.1.1', '10.0.0.1'] } }, changed: false }

  it('keeps everything for an empty search', () => {
    expect(search(facts, '  ')).toBe(facts)
  })
  it('keeps all the content of a name that matches, in any case', () => {
    expect(search(facts, 'ETH0')).toEqual({ ansible_facts: { ansible_eth0: { active: true, ipv4: { address: '10.0.0.5' } } } })
  })
  it('keeps the values that match, with the names that lead to them', () => {
    expect(search(facts, '10.0.0')).toEqual({ ansible_facts: { ansible_eth0: { ipv4: { address: '10.0.0.5' } }, ansible_dns: { nameservers: ['10.0.0.1'] } } })
  })
  it('gives nothing when nothing matches', () => {
    expect(search(facts, 'nowhere')).toBeUndefined()
  })
})
