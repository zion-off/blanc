import { copyFile } from 'node:fs/promises'
import path from 'node:path'
import type { Plugin } from 'vite'

const ENTRY = 'index.html'
const FALLBACK = '404.html'

export function spaFallback(): Plugin {
  let outDir = ''
  return {
    name: 'blanc-docs:spa-fallback',
    apply: 'build',
    configResolved(config) {
      outDir = path.resolve(config.root, config.build.outDir)
    },
    async closeBundle() {
      await copyFile(path.join(outDir, ENTRY), path.join(outDir, FALLBACK))
    },
  }
}
