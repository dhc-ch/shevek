// The help: a page of the user guide beside the page it is about, or full size.
import { useQuery } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link, Navigate, useLocation, useNavigate, useParams } from 'react-router'
import { Icon } from '../components/icons'
import { HelpContext, useHelp } from '../components/helpContext'
import { OwnMarkdown } from '../components/markdown'
import { ErrorNote, Loading } from '../components/ui'
import { guideLink, helpFor, INDEX, PORTAL_PAGES, searchGuide, type HelpRef } from '../lib/help'
import { currentLocale, tr } from '../lib/i18n'

const inPortal = (path: string) => /^\/portal(\/|$)/.test(path)
const pathOf = (r: HelpRef, portal: boolean) => (portal ? '/portal/help' : '/help') + (r.page === INDEX || portal ? '' : `/${r.page}`) + (r.anchor ? `#${r.anchor}` : '')

/** Holds the panel's state, and draws the panel beside its children. */
export function HelpProvider({ children }: { children: ReactNode }) {
  const [shown, setShown] = useState<HelpRef | null>(null)
  const back = useRef<HTMLElement | null>(null)
  const open = useCallback((ref: HelpRef) => {
    setShown((was) => {
      if (!was) back.current = document.activeElement as HTMLElement | null
      return ref
    })
  }, [])
  const close = useCallback(() => {
    setShown(null)
    back.current?.focus()
  }, [])
  const value = useMemo(() => ({ shown, open, close }), [shown, open, close])
  return (
    <HelpContext.Provider value={value}>
      {children}
      {shown && <Panel shown={shown} />}
    </HelpContext.Provider>
  )
}

export function HelpButton({ className }: { className: string }) {
  const help = useHelp()
  const { pathname } = useLocation()
  if (!help) return null
  const on = !!help.shown
  return (
    <button className={className} aria-expanded={on} aria-controls={on ? 'help' : undefined} aria-label={tr('Help')} title={tr('Help')} onClick={() => (on ? help.close() : help.open(helpFor(pathname) ?? { page: INDEX }))}>
      <Icon name="question" size={16} />
      <span className="help-word">{tr('Help')}</span>
    </button>
  )
}

function Panel({ shown }: { shown: HelpRef }) {
  const help = useHelp()!
  const { pathname } = useLocation()
  const portal = inPortal(pathname)
  const here = helpFor(pathname)
  const ref = useRef<HTMLElement>(null)
  useEffect(() => ref.current?.focus(), [])
  return (
    <aside
      ref={ref}
      id="help"
      className={portal ? 'help-panel in-portal' : 'help-panel'}
      aria-label={tr('Help')}
      tabIndex={-1}
      onKeyDown={(e) => {
        if (e.key !== 'Escape') return
        e.stopPropagation()
        help.close()
      }}
    >
      <div className="help-head">
        <strong>{tr('Help')}</strong>
        {!portal && shown.page !== INDEX && (
          <button className="btn sm ghost" onClick={() => help.open({ page: INDEX })}>
            {tr('All topics')}
          </button>
        )}
        {here && here.page !== shown.page && (
          <button className="btn sm ghost" onClick={() => help.open(here)}>
            {tr('This page')}
          </button>
        )}
        <Link to={pathOf(shown, portal)} className="btn sm icon ghost" style={{ marginLeft: 'auto' }} aria-label={tr('Open full size')} title={tr('Open full size')} onClick={help.close}>
          <Icon name="external" size={14} />
        </Link>
        <button className="btn sm icon ghost" onClick={help.close} aria-label={tr('Close help')} title={tr('Close help')}>
          <Icon name="x" size={14} />
        </button>
      </div>
      <Guide shown={shown} portal={portal} onGo={help.open} />
    </aside>
  )
}

/** The guide full size, at /help and /portal/help. */
export function HelpPage() {
  const { page } = useParams()
  const { pathname, hash } = useLocation()
  const nav = useNavigate()
  const portal = inPortal(pathname)
  const go = useCallback((r: HelpRef) => nav(pathOf(r, portal)), [nav, portal])
  if (portal && page) return <Navigate to="/portal/help" replace />
  const anchor = decodeURIComponent(hash.slice(1)) || undefined
  return (
    <div className={portal ? 'help-page' : 'page help-page'}>
      {page && (
        <Link to="/help" className="small">
          {tr('All topics')}
        </Link>
      )}
      <Guide shown={{ page: portal ? PORTAL_PAGES[0] : (page ?? INDEX), anchor }} portal={portal} onGo={go} />
    </div>
  )
}

function Guide({ shown, portal, onGo }: { shown: HelpRef; portal: boolean; onGo: (r: HelpRef) => void }) {
  const { page, anchor } = shown
  const content = useQuery({ queryKey: ['guide'], queryFn: () => import('./guide'), staleTime: Infinity })
  const box = useRef<HTMLDivElement>(null)
  const [q, setQ] = useState('')
  const loaded = !!content.data
  useEffect(() => {
    if (!loaded) return
    const target = anchor ? document.getElementById('guide-' + anchor) : box.current
    // The pictures above the target move it when they load.
    const show = () => target?.scrollIntoView({ block: 'start' })
    show()
    const late = [...(box.current?.querySelectorAll('img') ?? [])].filter((i) => !i.complete)
    if (anchor) late.forEach((i) => i.addEventListener('load', show, { once: true }))
    return () => late.forEach((i) => i.removeEventListener('load', show))
  }, [loaded, page, anchor])
  useEffect(() => setQ(''), [page, anchor])
  const found = useMemo(() => (content.data ? searchGuide(content.data.guideSections, q) : []), [content.data, q])

  if (content.error) return <ErrorNote error={content.error} />
  if (!content.data) return <Loading />
  const text = content.data.guide[page]
  const link = (r: HelpRef, children: ReactNode) => (
    <Link
      to={pathOf(r, portal)}
      onClick={(e) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey) return
        e.preventDefault()
        onGo(r)
      }}
    >
      {children}
    </Link>
  )
  return (
    <div className="help-body" ref={box}>
      {page === INDEX && (
        <div className="help-search">
          <label htmlFor="help-search" className="sr-only">
            {tr('Search the help')}
          </label>
          <input id="help-search" type="search" className="input" value={q} placeholder={tr('Search the help')} onChange={(e) => setQ(e.target.value)} autoComplete="off" />
        </div>
      )}
      {currentLocale() !== 'en' && <p className="small muted">{tr('The help is in English for now.')}</p>}
      {page === INDEX && q.trim() ? (
        <div role="status">
          {found.length ? (
            <ul className="help-found" lang="en">
              {found.map((s) => (
                <li key={s.page + '#' + (s.anchor ?? '')}>
                  {link({ page: s.page, anchor: s.anchor }, s.title)}
                  {s.under && <span className="small muted"> {s.under}</span>}
                </li>
              ))}
            </ul>
          ) : (
            <p className="muted">{tr('Nothing matches. Try another word.')}</p>
          )}
        </div>
      ) : text === undefined ? (
        <p>{tr('This help page does not exist.')}</p>
      ) : (
        <div lang="en">
          <OwnMarkdown
            text={text}
            anchor="guide-"
            link={(href, children) => {
              const to = guideLink(page, href)
              if (typeof to !== 'string') return portal && !PORTAL_PAGES.includes(to.page) ? children : link(to, children)
              if (portal) return children
              return (
                <a href={to} target="_blank" rel="noopener noreferrer">
                  {children} <Icon name="external" size={11} />
                </a>
              )
            }}
            image={(src, alt) => (
              <a href={content.data.images[src.replace('images/', '')]} target="_blank" rel="noopener noreferrer">
                <img src={content.data.images[src.replace('images/', '')]} alt={alt} />
              </a>
            )}
          />
        </div>
      )}
    </div>
  )
}
