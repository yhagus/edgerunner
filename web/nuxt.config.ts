export default defineNuxtConfig({
  compatibilityDate: '2026-12-01',
  modules: ['@nuxt/ui'],
  ssr: false,
  experimental: { viewTransition: true },
  devtools: { enabled: false },
  telemetry: false,

  // Set with NUXT_PUBLIC_API_BASE_URL when building. Empty means that the API
  // answers under /api on the dashboard's own origin.
  runtimeConfig: { public: { apiBaseUrl: '' } },
  $development: { runtimeConfig: { public: { apiBaseUrl: 'http://localhost:8000' } } },

  app: {
    head: {
      htmlAttrs: { lang: 'en' },
      meta: [
        { name: 'robots', content: 'noindex, nofollow, noarchive' },
        { name: 'referrer', content: 'no-referrer' },
      ],
      link: [{ rel: 'icon', type: 'image/svg+xml', href: '/edgerunner.svg' }],
    },
  },
  css: ['~/assets/css/main.css'],
  ui: {
    // System fonts: nothing to download at build time or on a closed network.
    fonts: false,
    theme: { defaultVariants: { size: 'sm' } },
    experimental: { componentDetection: true },
  },
  icon: {
    // There is no server to fetch icons from, so the bundle holds every icon
    // that the sources name.
    provider: 'none',
    clientBundle: { scan: { globInclude: ['app/**/*.{vue,ts}'] } },
  },

  hooks: {
    // One HTML shell serves every route.
    'prerender:routes': ({ routes }) => routes.clear(),
  },

  typescript: { strict: true, tsConfig: { compilerOptions: { noUncheckedIndexedAccess: true } } },
})
