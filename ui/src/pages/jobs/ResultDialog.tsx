import { useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import type { JobEvent } from '../../api/types'
import { Diffs } from '../../components/Diffs'
import { Dialog } from '../../components/overlay'
import { Cell, KV } from '../../components/ui'
import { absolute } from '../../lib/format'
import { asIs, number, tr } from '../../lib/i18n'
import { CopyButton } from '../admin/common'
import { word } from './events'
import { MAX_SHOWN, search, taskResult, type TaskResult } from './result'

/** Everything Ansible returned for a task on a host. */
export function ResultDialog({ event, onClose }: { event: JobEvent; onClose: () => void }) {
  const r = useMemo(() => taskResult(event), [event])
  const tabs = useMemo(() => tabsOf(r), [r])
  const [open, setOpen] = useState(tabs[0].key)
  const list = useRef<HTMLDivElement>(null)
  const onKey = (e: KeyboardEvent) => {
    const by = { ArrowRight: 1, ArrowLeft: -1 }[e.key]
    if (!by) return
    e.preventDefault()
    const i = (tabs.findIndex((t) => t.key === open) + by + tabs.length) % tabs.length
    setOpen(tabs[i].key)
    list.current?.querySelectorAll<HTMLButtonElement>('[role="tab"]')[i].focus()
  }
  return (
    <Dialog title={r.task || r.module} label={tr('Result of {task} on {host}', { task: r.task || r.module, host: r.host })} onClose={onClose} wide>
      <div className="row result-head">
        <Cell state={r.state} />
        <b>{stateText(r)}</b>
        <span className="mono">{r.hostId ? <Link to={`/hosts/${r.hostId}`}>{r.host}</Link> : r.host}</span>
        {r.item !== undefined && <span className="mono small muted">{tr('item {item}', { item: r.item })}</span>}
        <span className="mono small muted">{r.module}</span>
      </div>
      {r.hidden && <div className="notice">{tr('This task has no_log, so Ansible keeps its result hidden.')}</div>}
      <div ref={list} className="tabs" role="tablist" onKeyDown={onKey}>
        {tabs.map((t) => (
          <button key={t.key} type="button" role="tab" id={`result-tab-${t.key}`} aria-selected={t.key === open} aria-controls="result-panel" tabIndex={t.key === open ? 0 : -1} className={`tab ${t.key === open ? 'active' : ''}`} onClick={() => setOpen(t.key)}>
            {t.label}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="result-panel" aria-labelledby={`result-tab-${open}`}>
        {tabs.find((t) => t.key === open)?.body}
      </div>
    </Dialog>
  )
}

function stateText(r: TaskResult): string {
  if (r.retried) return tr('failed, retrying')
  if (r.ignored) return tr('failed, ignored')
  return word[r.state]
}

function tabsOf(r: TaskResult): { key: string; label: string; body: ReactNode }[] {
  return [
    r.data && { key: 'data', label: tr('Data'), body: <Data data={r.data} /> },
    r.stdout && { key: 'stdout', label: tr('Output'), body: <Text key="stdout" text={r.stdout} /> },
    r.stderr && { key: 'stderr', label: tr('Error output'), body: <Text key="stderr" text={r.stderr} /> },
    r.diffs.length > 0 && { key: 'diff', label: tr('Changes'), body: <div className="result-diffs"><Diffs diffs={r.diffs} /></div> },
    { key: 'details', label: tr('Details'), body: <Details r={r} /> },
  ].filter((t) => !!t)
}

function Data({ data }: { data: Record<string, unknown> }) {
  const [q, setQ] = useState('')
  const all = useMemo(() => JSON.stringify(data, null, 2), [data])
  const shown = useMemo(() => (q.trim() ? JSON.stringify(search(data, q), null, 2) : all), [data, q, all])
  return (
    <Text
      text={shown ?? ''}
      copy={all}
      empty={tr('Nothing matches.')}
      tools={<input className="input mono" type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder={tr('Search names and values')} aria-label={tr('Search names and values')} />}
    />
  )
}

function Text({ text, copy = text, empty, tools }: { text: string; copy?: string; empty?: string; tools?: ReactNode }) {
  return (
    <>
      <div className="row result-tools">
        {tools}
        <span style={{ marginLeft: 'auto' }}>
          <CopyButton text={copy} label={tr('Copy')} />
        </span>
      </div>
      {text ? (
        <pre className="code result-text" tabIndex={0}>
          {text.slice(0, MAX_SHOWN)}
        </pre>
      ) : (
        <p className="small muted">{empty}</p>
      )}
      {text.length > MAX_SHOWN && <p className="small muted">{tr('Only the first {n} characters are shown. Copy takes all of it.', { n: number(MAX_SHOWN) })}</p>}
    </>
  )
}

function Details({ r }: { r: TaskResult }) {
  const mono = (s: string) => s && <span className="mono">{s}</span>
  const items: [string, ReactNode][] = [
    [tr('Message'), r.message && <span style={{ whiteSpace: 'pre-wrap' }}>{r.message}</span>],
    [asIs('Play'), r.play],
    [tr('Module'), mono(r.module)],
    [tr('Command'), mono(r.command)],
    [tr('Arguments'), mono(r.args)],
    [tr('Task file'), mono(r.path)],
    [tr('Started'), r.start && absolute(r.start)],
    [tr('Finished'), r.end && absolute(r.end)],
    [tr('Duration'), r.secs !== undefined && tr('{n} s', { n: number(Math.round(r.secs * 100) / 100) })],
  ]
  return <KV items={items.filter(([, v]) => v)} />
}
