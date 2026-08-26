export default defineNuxtConfig({
  compatibilityDate: '2025-05-15',
  devtools: { enabled: false },
  modules: ['@nuxtjs/tailwindcss'],
  tailwindcss: { cssPath: '~/assets/css/main.css' },
  vite: {
    server: {
      allowedHosts: true
    }
  },
  runtimeConfig: {
    public: {
      turnstileSiteKey: process.env.NUXT_PUBLIC_TURNSTILE_SITE_KEY || '1x00000000000000000000AA'
    }
  },
  nitro: {
    devProxy: {
      '/api': { target: `${process.env.API_ORIGIN || 'http://127.0.0.1:8080'}/api`, changeOrigin: true }
    }
  },
  app: {
    head: {
      title: '邀请互助 · 抽福袋',
      meta: [
        { name: 'description', content: '实时发布和领取可用福袋码。' },
        { name: 'robots', content: 'noindex,nofollow,noarchive' },
        { name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover' }
      ]
    }
  }
})
