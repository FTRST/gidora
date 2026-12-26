import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'
import { licenses } from './licenses.ts'
import { mockApi } from './mock/plugin.ts'

export default defineConfig(({ mode }) => ({
  plugins: [vue(), tailwindcss(), licenses, mode === 'mock' && mockApi()],
  server: {
    // `npm run dev` expects the Go server on its default address.
    proxy: mode === 'mock' ? undefined : { '/rest': 'http://127.0.0.1:8080', '/healthz': 'http://127.0.0.1:8080' },
  },
  build: { modulePreload: { polyfill: false }, assetsInlineLimit: 0 },
  test: { environment: 'happy-dom', include: ['{src,mock}/**/*.test.ts'] },
}))
