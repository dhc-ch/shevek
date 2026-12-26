import type { JobEvent } from '../../api/types'
import { taskDiffs, type TaskDiff } from '../../lib/diff'
import { projectPath, stateOf, type TaskState } from './events'

/** The most characters of a result the window shows at once: the page stays quick, and copying takes all of it. */
export const MAX_SHOWN = 200_000

export interface TaskResult {
  host: string
  hostId?: number
  task: string
  play: string
  state: TaskState
  /** It failed, and the play went on: ignore_errors, or a retry. */
  ignored: boolean
  retried: boolean
  module: string
  /** In a loop, the item this result is for. */
  item?: string
  command: string
  args: string
  path: string
  start: string
  end: string
  secs?: number
  message: string
  /** no_log: Ansible kept the result to itself. */
  hidden: boolean
  data?: Record<string, unknown>
  stdout: string
  stderr: string
  diffs: TaskDiff[]
}

const text = (v: unknown): string => (typeof v === 'string' ? v : v === undefined || v === null ? '' : JSON.stringify(v))
const firstText = (...vs: unknown[]): string => (vs.find((v) => typeof v === 'string' && v.trim()) as string | undefined) ?? ''

/** Whether an event is a task's result on a host, which the window can show. */
export function hasResult(e: JobEvent): boolean {
  return !!e.host_name && stateOf(e) !== undefined
}

/** What the window shows of a task's result on a host. */
export function taskResult(e: JobEvent): TaskResult {
  const d = (e.event_data ?? {}) as Record<string, unknown>
  const res = d.res && typeof d.res === 'object' ? (d.res as Record<string, unknown>) : undefined
  const hidden = typeof res?.censored === 'string' || res?._ansible_no_log === true
  const secs = Number(d.duration ?? NaN)
  const item = res?._ansible_item_label ?? res?.item
  return {
    host: e.host_name,
    hostId: e.host ?? undefined,
    task: e.task,
    play: e.play,
    state: stateOf(e) ?? 'none',
    ignored: e.event.endsWith('_failed') && !!d.ignore_errors,
    retried: e.event === 'runner_retry',
    module: text(d.resolved_action) || text(d.task_action),
    item: e.event.startsWith('runner_item_') && item !== undefined ? text(item) : undefined,
    command: Array.isArray(res?.cmd) ? res.cmd.map(text).join(' ') : text(res?.cmd),
    args: text(d.task_args),
    path: d.task_path ? projectPath(text(d.task_path)) : '',
    start: text(d.start),
    end: text(d.end),
    secs: isNaN(secs) ? undefined : secs,
    message: text(res?.msg),
    hidden,
    data: res && !hidden && Object.keys(res).length ? res : undefined,
    stdout: hidden ? '' : firstText(res?.stdout, res?.module_stdout),
    stderr: hidden ? '' : firstText(res?.stderr, res?.module_stderr),
    diffs: hidden ? [] : taskDiffs(res),
  }
}

/**
 * The parts of a value that match a search: a key that contains it, with all
 * its content, or a value that does. Undefined when nothing matches.
 */
export function search(value: unknown, q: string): unknown {
  const needle = q.trim().toLowerCase()
  if (!needle) return value
  const pick = (v: unknown): unknown => {
    if (Array.isArray(v)) {
      const kept = v.map(pick).filter((x) => x !== undefined)
      return kept.length ? kept : undefined
    }
    if (v && typeof v === 'object') {
      const kept = Object.entries(v).flatMap(([k, x]) => {
        const p = k.toLowerCase().includes(needle) ? x : pick(x)
        return p === undefined ? [] : [[k, p] as const]
      })
      return kept.length ? Object.fromEntries(kept) : undefined
    }
    return String(v).toLowerCase().includes(needle) ? v : undefined
  }
  return pick(value)
}
