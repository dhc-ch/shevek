import starlight from '@astrojs/starlight'
import { defineConfig } from 'astro/config'
import { base, origin, repo } from './site.mjs'
import sidebar from './src/sidebar.json' with { type: 'json' }

export default defineConfig({
  site: origin,
  base,
  trailingSlash: 'always',
  devToolbar: { enabled: false },
  integrations: [
    starlight({
      title: 'Shevek',
      logo: { src: './public/favicon.svg' },
      social: [{ icon: 'github', label: 'GitHub', href: repo }],
      customCss: ['./src/styles/fonts.css', './src/styles/docs.css'],
      components: { Footer: './src/components/DocsFooter.astro' },
      sidebar,
    }),
  ],
})
