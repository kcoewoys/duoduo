import { defineConfig, devices } from '@playwright/test'

export default defineConfig({
  testDir: '.',
  timeout: 30_000,
  use: {
    baseURL: process.env.BASE_URL || 'http://127.0.0.1:3000',
    ...devices['iPhone 13'],
    browserName: 'chromium'
  },
  webServer: [
    {
      command: 'cd ../../server && go run ./cmd/api',
      url: 'http://127.0.0.1:8080/healthz',
      reuseExistingServer: true,
      timeout: 120_000
    },
    {
      command: 'npm run dev -- --host 127.0.0.1',
      cwd: '..',
      url: 'http://127.0.0.1:3000',
      reuseExistingServer: true,
      timeout: 120_000
    }
  ]
})
