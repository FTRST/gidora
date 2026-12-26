import type { IncomingMessage, ServerResponse } from 'node:http'
import type { Plugin } from 'vite'
import { createMockServer } from './server.ts'

/** Answers /rest/ requests from the mock server, in `vite` and `vite preview`. */
export function mockApi(): Plugin {
  const handle = createMockServer()
  async function middleware(req: IncomingMessage, res: ServerResponse, next: (error?: unknown) => void) {
    if (!req.url?.startsWith('/rest/')) return next()
    try {
      const chunks: Buffer[] = []
      for await (const chunk of req) chunks.push(chunk as Buffer)
      const method = req.method ?? 'GET'
      const hasBody = method !== 'GET' && method !== 'HEAD' && chunks.length > 0
      const reply = await handle(new Request(`http://${req.headers.host}${req.url}`, {
        method, ...(hasBody && { body: Buffer.concat(chunks), headers: { 'Content-Type': req.headers['content-type'] ?? '' } }),
      }))
      res.writeHead(reply.status, Object.fromEntries(reply.headers))
      res.end(Buffer.from(await reply.arrayBuffer()))
    } catch (error) {
      next(error)
    }
  }
  return {
    name: 'gidora-mock-api',
    configureServer: (server) => void server.middlewares.use(middleware),
    configurePreviewServer: (server) => void server.middlewares.use(middleware),
  }
}
