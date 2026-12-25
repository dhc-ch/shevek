import { createContext, Fragment, useContext, type ReactNode } from 'react'
import { parseMarkdown, plainText, slug, type Block, type Inline } from '../lib/markdown'

const external = { target: '_blank', rel: 'noopener noreferrer nofollow' }

interface Render {
  /** What the headings' ids start with. */
  anchor: string
  link?: (href: string, children: ReactNode) => ReactNode
  image?: (src: string, alt: string) => ReactNode
}

const MdContext = createContext<Render>({ anchor: 'readme-' })

function MdInlines({ xs }: { xs: Inline[] }) {
  const { anchor, link: ownLink, image } = useContext(MdContext)
  return (
    <>
      {xs.map((x, i) => {
        switch (x.t) {
          case 'text':
            return <Fragment key={i}>{x.text}</Fragment>
          case 'code':
            return <code key={i}>{x.text}</code>
          case 'em':
            return (
              <em key={i}>
                <MdInlines xs={x.children} />
              </em>
            )
          case 'strong':
            return (
              <strong key={i}>
                <MdInlines xs={x.children} />
              </strong>
            )
          case 'del':
            return (
              <del key={i}>
                <MdInlines xs={x.children} />
              </del>
            )
          case 'br':
            return <br key={i} />
          case 'link':
            return ownLink ? (
              <Fragment key={i}>{ownLink(x.href, <MdInlines xs={x.children} />)}</Fragment>
            ) : x.href.startsWith('#') ? (
              <a key={i} href={'#' + anchor + x.href.slice(1)}>
                <MdInlines xs={x.children} />
              </a>
            ) : (
              <a key={i} href={x.href} {...external}>
                <MdInlines xs={x.children} />
              </a>
            )
          case 'image':
            return image ? <Fragment key={i}>{image(x.src, x.alt)}</Fragment> : null
        }
        return null
      })}
    </>
  )
}

function MdBlocks({ blocks }: { blocks: Block[] }) {
  const { anchor } = useContext(MdContext)
  return (
    <>
      {blocks.map((b, i) => {
        switch (b.t) {
          case 'heading': {
            const H = `h${Math.min(b.level + 1, 6)}` as 'h2'
            return (
              <H key={i} id={anchor + slug(plainText(b.children))}>
                <MdInlines xs={b.children} />
              </H>
            )
          }
          case 'para':
            return (
              <p key={i}>
                <MdInlines xs={b.children} />
              </p>
            )
          case 'code':
            return (
              <pre key={i} className="code">
                {b.text}
              </pre>
            )
          case 'rule':
            return <hr key={i} />
          case 'quote':
            return (
              <blockquote key={i}>
                <MdBlocks blocks={b.children} />
              </blockquote>
            )
          case 'list': {
            const items = b.items.map((it, j) => {
              const first = it[0]
              return <li key={j}>{it.length === 1 && first.t === 'para' ? <MdInlines xs={first.children} /> : <MdBlocks blocks={it} />}</li>
            })
            return b.ordered ? (
              <ol key={i} start={b.start}>
                {items}
              </ol>
            ) : (
              <ul key={i}>{items}</ul>
            )
          }
          case 'table':
            return (
              <div key={i} className="table-wrap">
                <table className="data">
                  <thead>
                    <tr>
                      {b.head.map((c, j) => (
                        <th key={j}>
                          <MdInlines xs={c} />
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {b.rows.map((r, j) => (
                      <tr key={j}>
                        {r.map((c, k) => (
                          <td key={k}>
                            <MdInlines xs={c} />
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )
        }
        return null
      })}
    </>
  )
}

/** A README in Markdown, without its HTML. */
export function Markdown({ text }: { text: string }) {
  return (
    <div className="md">
      <MdBlocks blocks={parseMarkdown(text)} />
    </div>
  )
}

/** Markdown that ships with the UI, whose links and images the caller renders. */
export function OwnMarkdown({ text, ...render }: { text: string } & Required<Render>) {
  return (
    <MdContext.Provider value={render}>
      <div className="md">
        <MdBlocks blocks={parseMarkdown(text, true)} />
      </div>
    </MdContext.Provider>
  )
}
