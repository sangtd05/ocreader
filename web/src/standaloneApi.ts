import { createReaderApi, type ApiTransport, type ReaderApi } from './apiCore'

export function createStandaloneApi(ticket: string): ReaderApi {
  const base = '/books-reader/api'
  async function request(method: string, path: string, opts: { params?: Record<string, unknown>; body?: unknown; blob?: boolean } = {}): Promise<any> {
    const url = new URL(base + path, window.location.origin)
    if (opts.params) {
      for (const [key, value] of Object.entries(opts.params)) {
        if (value !== undefined && value !== null) url.searchParams.set(key, String(value))
      }
    }
    const headers: Record<string, string> = { 'X-Reader-Ticket': ticket }
    let body: string | undefined
    if (opts.body !== undefined) {
      headers['Content-Type'] = 'application/json'
      body = JSON.stringify(opts.body)
    }
    const res = await fetch(url.toString(), { method, headers, body })
    if (!res.ok) {
      const text = await res.text()
      throw new Error(text || `Request failed (${res.status})`)
    }
    if (res.status === 204) return null
    if (opts.blob) return await res.blob()
    const type = res.headers.get('content-type') || ''
    return type.includes('application/json') ? await res.json() : await res.text()
  }
  const transport: ApiTransport = {
    get: (path, params) => request('GET', path, { params }),
    post: (path, body) => request('POST', path, { body }),
    put: (path, body) => request('PUT', path, { body }),
    del: (path, params) => request('DELETE', path, { params }),
    getBlob: (path) => request('GET', path, { blob: true })
  }
  return createReaderApi(transport)
}
