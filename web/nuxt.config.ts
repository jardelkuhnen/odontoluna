// https://nuxt.com/docs/api/configuration/nuxt-config
export default defineNuxtConfig({
  modules: [
    '@nuxt/eslint',
    '@nuxt/ui'
  ],

  // Design system em components/ui/ sem prefixo: <PageHeader>, não <UiPageHeader>.
  components: [
    {
      path: '~/components',
      pathPrefix: false
    }
  ],

  devtools: {
    enabled: true
  },

  app: {
    head: {
      title: 'OdontoLuna',
      htmlAttrs: { lang: 'pt-BR' },
      meta: [
        { name: 'theme-color', content: '#968573' }
      ],
      link: [
        { rel: 'icon', type: 'image/png', sizes: '32x32', href: '/icon-32.png' },
        { rel: 'icon', type: 'image/png', sizes: '16x16', href: '/icon-16.png' },
        { rel: 'icon', href: '/favicon.ico', sizes: '16x16 32x32 48x48' },
        { rel: 'apple-touch-icon', sizes: '180x180', href: '/apple-touch-icon.png' },
        { rel: 'manifest', href: '/site.webmanifest' }
      ]
    }
  },

  css: ['~/assets/css/main.css'],

  // Claro por padrão; o modo escuro é opcional pelo botão do cabeçalho.
  // ``preference`` e ``fallback`` evitam flash no SSR antes da hidratação.
  colorMode: {
    preference: 'light',
    fallback: 'light'
  },

  runtimeConfig: {
    // NUXT_API_BASE_SERVER: endereço da API visto pelo SSR (no docker-compose,
    // http://api:8080/api/v1). Vazio usa o público.
    apiBaseServer: '',
    public: {
      // NUXT_PUBLIC_API_BASE (docker-compose.yml)
      apiBase: 'http://localhost:8080/api/v1'
    }
  },

  compatibilityDate: '2025-01-15',

  eslint: {
    config: {
      stylistic: {
        commaDangle: 'never',
        braceStyle: '1tbs'
      }
    }
  },

  // Empacota no cliente todo ícone `i-lucide-*` usado no código, evitando
  // o ícone errado por um instante enquanto o @nuxt/icon busca sob demanda.
  icon: {
    clientBundle: {
      scan: true,
      sizeLimitKb: 512
    }
  }
})
