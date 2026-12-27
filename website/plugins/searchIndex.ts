import { readdir, readFile } from 'node:fs/promises'
import type { ServerResponse } from 'node:http'
import path from 'node:path'
import type { IndexFile } from 'pagefind'
import type { Logger, Plugin } from 'vite'
import { BUNDLE_DIRECTORY } from '../src/search/bundleDirectory.ts'
import { buildIndex } from './search/buildIndex.ts'
import { renderDocument } from './search/renderDocument.ts'

const DOCUMENT_EXTENSION = '.md'

const CONTENT_TYPES: Readonly<Record<string, string>> = {
  '.css': 'text/css',
  '.js': 'text/javascript',
  '.json': 'application/json',
}

async function indexDocuments(docsDir: string, logger: Logger): Promise<IndexFile[]> {
  const names = (await readdir(docsDir)).filter((name) => name.endsWith(DOCUMENT_EXTENSION))
  const documents = await Promise.all(
    names.sort().map(async (name) => {
      const file = path.join(docsDir, name)
      return renderDocument({ path: file, content: await readFile(file, 'utf8') })
    }),
  )
  const files = await buildIndex(documents)
  logger.info(`search: indexed ${documents.length} documents into ${files.length} files`)
  return files
}

function send(response: ServerResponse, file: IndexFile): void {
  const type = CONTENT_TYPES[path.extname(file.path)] ?? 'application/octet-stream'
  response.setHeader('Content-Type', type)
  response.setHeader('Cache-Control', 'no-cache')
  response.end(file.content)
}

export function searchIndex(docsDir: string): Plugin {
  let base = '/'
  let logger: Logger
  return {
    name: 'blanc-docs:search-index',
    configResolved(config) {
      base = config.base
      logger = config.logger
    },
    async generateBundle() {
      for (const file of await indexDocuments(docsDir, logger)) {
        this.emitFile({
          type: 'asset',
          fileName: `${BUNDLE_DIRECTORY}/${file.path}`,
          source: file.content,
        })
      }
    },
    configureServer(server) {
      let latest: Promise<IndexFile[]> | undefined
      let stale = true

      const currentIndex = () => {
        if (stale || latest === undefined) {
          stale = false
          const previous = latest ?? Promise.resolve([])
          latest = previous
            .catch(() => [])
            .then(() => indexDocuments(docsDir, logger))
            .catch((error: unknown) => {
              stale = true
              throw error
            })
        }
        return latest
      }

      server.watcher.add(docsDir)
      server.watcher.on('all', (_event, file) => {
        if (path.dirname(file) === docsDir) {
          stale = true
        }
      })
      server.middlewares.use(`${base}${BUNDLE_DIRECTORY}/`, (request, response, next) => {
        const requested = new URL(request.url ?? '/', 'http://localhost').pathname.slice(1)
        currentIndex().then(
          (files) => {
            const file = files.find((candidate) => candidate.path === requested)
            if (file === undefined) {
              logger.warn(`search: no index file named ${requested}`)
              response.statusCode = 404
              response.end()
              return
            }
            send(response, file)
          },
          (error: unknown) => {
            logger.error(`search: indexing failed: ${String(error)}`)
            next(error)
          },
        )
      })
    },
  }
}
