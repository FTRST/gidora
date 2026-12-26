import { readFileSync } from 'node:fs'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import type { Plugin } from 'vite'
import { defineConfig } from 'vitest/config'
import { mockApi } from './mock/plugin.ts'

// The font's licence must travel with every copy of the font.
const fontLicense: Plugin = {
  name: 'font-license',
  generateBundle() {
    this.emitFile({ type: 'asset', fileName: 'assets/GlacialIndifference-OFL.txt', source: readFileSync(new URL('./src/assets/fonts/OFL.txt', import.meta.url)) })
  },
}

export default defineConfig(({ mode }) => ({
  plugins: [vue(), tailwindcss(), fontLicense, mode === 'mock' && mockApi()],
  server: {
    // `npm run dev` expects the Go server on its default address.
    proxy: mode === 'mock' ? undefined : { '/rest': 'http://127.0.0.1:8080', '/healthz': 'http://127.0.0.1:8080' },
  },
  build: { modulePreload: { polyfill: false }, assetsInlineLimit: 0 },
  test: { environment: 'happy-dom', include: ['{src,mock}/**/*.test.ts'] },
}))
