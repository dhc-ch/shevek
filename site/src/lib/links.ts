import { base, repo } from '../../site.mjs'

/** A page of the site: to('docs/portal/#approvals'). */
export const to = (path = '') => base + path

/** A file of the repository, on GitHub. */
export const source = (path: string) => `${repo}/blob/main/${path}`
export { repo }

export const trademark =
  'Ansible, AWX and Red Hat are trademarks of Red Hat, Inc. Shevek is an independent project, not affiliated with Red Hat or endorsed by it.'
