import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import path from 'node:path'
import { defineConfig } from 'vitest/config'
import { spaFallback } from './plugins/spaFallback.ts'

const REPOSITORY_ROOT = path.resolve(import.meta.dirname, '..')

export default defineConfig({
  base: process.env.DOCS_BASE ?? '/',
  plugins: [react(), tailwindcss(), spaFallback()],
  resolve: {
    alias: { '@': path.resolve(import.meta.dirname, 'src') },
  },
  server: {
    fs: { allow: [import.meta.dirname, REPOSITORY_ROOT] },
  },
  test: {
    environment: 'node',
    include: ['src/**/*.test.ts'],
  },
})
