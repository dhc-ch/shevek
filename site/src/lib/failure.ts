// The failed job of the demo content (scripts/seed-demo.py), on 7 of its 11 hosts.
export const tasks = ['Pull image', 'Drain', 'Render config', 'Wait for /healthz', 'Enable']
export const hosts = [
  ...['eu2-03', 'eu2-06', 'eu2-07'].map((n) => ({ name: `checkout-${n}`, failed: true })),
  ...['eu1-01', 'eu1-02', 'eu1-03', 'eu2-01'].map((n) => ({ name: `checkout-${n}`, failed: false })),
]

const FAILS_AT = 3

export function cell(host: { failed: boolean }, task: number): { state: string; label: string } {
  if (task < FAILS_AT) return { state: 'changed', label: 'changed' }
  if (!host.failed) return { state: 'ok', label: 'ok' }
  return task === FAILS_AT ? { state: 'failed', label: 'failed' } : { state: 'none', label: 'not run' }
}

const detail: Record<string, string> = {
  failed:
    '<code>Status code was 503 and not [200]: HTTP Error 503: Service Unavailable</code><p>2 other hosts failed here too. Since the last success, <b>app_version</b> changed.</p>',
  none: '<p>The host failed on the task before, so this one never ran.</p>',
  changed: '<p>The task changed something on this host.</p>',
  ok: '<p>The host was already as the task wants it.</p>',
}

export function why(host: number, task: number): string {
  const { state, label } = cell(hosts[host], task)
  return `<strong>${tasks[task]} on ${hosts[host].name}: ${label}</strong>${detail[state]}`
}
