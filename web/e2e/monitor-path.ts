import { once } from 'node:events'
import { createServer, request } from 'node:http'
import { connect, type Socket } from 'node:net'
import type { Page } from '@playwright/test'

// Model the /mon/ reverse proxy, including live desktop revocation. A proxy
// can prefix links and API literals, but cannot see the URLs assembled by JS.
export async function serveMonitorPath(page: Page, backend: string) {
  const host = '127.0.0.1'
  const port = Number(new URL(backend).port)
  const escaped = new Set<string>()
  const sockets = new Set<Socket>()
  function upstream(raw = '') {
    if (raw.startsWith('/mon/')) return raw.slice(4)
    escaped.add(raw.split('?')[0]!)
    return ''
  }

  const proxy = createServer((req, res) => {
    const path = upstream(req.url)
    if (!path) return res.writeHead(404).end()
    const headers = { ...req.headers, 'accept-encoding': 'identity' }
    const next = request({ host, port, path, method: req.method, headers }, reply => {
      const type = reply.headers['content-type'] ?? ''
      const status = reply.statusCode ?? 502
      if (!type.startsWith('text/html') && !type.includes('javascript')) {
        res.writeHead(status, reply.headers)
        reply.pipe(res)
        return
      }
      delete reply.headers['content-length']
      res.writeHead(status, reply.headers)
      let raw = ''
      reply.setEncoding('utf8')
      reply.on('data', chunk => { raw += chunk })
      reply.on('end', () => res.end(type.startsWith('text/html')
        ? raw.replaceAll(/(src|href)="\//g, '$1="/mon/')
        : raw.replaceAll('/api/', '/mon/api/')))
    })
    next.on('error', () => res.destroy())
    res.on('close', () => next.destroy())
    req.pipe(next)
  })
  proxy.on('upgrade', (req, client, head) => {
    const path = upstream(req.url)
    if (!path) return client.destroy()
    const server = connect(port, host)
    for (const [socket, peer] of [[server, client], [client, server]] as const) {
      socket.on('error', () => peer.destroy())
      socket.on('close', () => peer.destroy())
    }
    server.write(`GET ${path} HTTP/1.1\r\n`)
    for (let i = 0; i < req.rawHeaders.length; i += 2) server.write(`${req.rawHeaders[i]}: ${req.rawHeaders[i+1]}\r\n`)
    server.write('\r\n')
    server.write(head)
    client.pipe(server).pipe(client)
  })
  proxy.on('connection', socket => {
    sockets.add(socket)
    socket.on('close', () => sockets.delete(socket))
  })
  page.once('close', () => {
    proxy.close()
    for (const socket of sockets) socket.destroy()
  })
  proxy.listen(0, host)
  await once(proxy, 'listening')
  const address = proxy.address()
  if (!address || typeof address === 'string') throw new Error('Missing proxy address')
  return { origin: 'http://' + host + ':' + address.port, escaped }
}
