import type { Config } from 'tailwindcss'

export default <Partial<Config>>{
  content: [
    './components/**/*.{vue,js,ts}',
    './pages/**/*.vue',
    './app.vue'
  ],
  theme: {
    extend: {
      colors: {
        ink: '#162033',
        brand: '#3867f4',
        paper: '#f4f6fa'
      },
      boxShadow: {
        card: '0 14px 40px rgba(22, 32, 51, 0.08)'
      }
    }
  }
}
