// GitHub Pages decides the address, and its workflow passes it on. Without one, the site is built for the address
// Pages gives a repository without a domain.
const url = new URL(process.env.SITE_URL || 'https://dhc-ch.github.io/shevek/')

export const origin = url.origin
export const base = url.pathname.replace(/\/*$/, '/')
export const repo = 'https://github.com/dhc-ch/shevek'
