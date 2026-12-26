import { defineConfig, devices } from '@playwright/test'

// Runs against the real Go binary with the built web app inside it, and the
// database that GIDORA_DATABASE_URL names. Tests start signed in.
export default defineConfig({
  testDir: 'e2e',
  globalSetup: './e2e/setup.ts',
  forbidOnly: !!process.env.CI,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: { baseURL: 'http://127.0.0.1:8080', storageState: 'e2e/.session.json', trace: 'retain-on-failure' },
  webServer: { command: '../gidora', url: 'http://127.0.0.1:8080/healthz' },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'phone', use: { ...devices['Pixel 7'] } },
  ],
})
