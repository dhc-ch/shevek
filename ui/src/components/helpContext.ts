import { createContext, useContext } from 'react'
import type { HelpRef } from '../lib/help'

export interface Help {
  /** What the help panel shows, or null when it is closed. */
  shown: HelpRef | null
  open: (ref: HelpRef) => void
  close: () => void
}

/** Null where there is no help, as before sign-in. */
export const HelpContext = createContext<Help | null>(null)
export const useHelp = () => useContext(HelpContext)
