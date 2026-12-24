const CACHE_NAME = 'ocreader-sections-v1'

let baseUrl = new URL('./', window.location.href).href
let registration: Promise<ServiceWorkerRegistration | null> | null = null
let counter = 0

export function configureSectionServing(base: string): void {
  baseUrl = base.endsWith('/') ? base : `${base}/`
  registration = null
}

function workerAvailable(): boolean {
  return typeof navigator !== 'undefined'
    && 'serviceWorker' in navigator
    && typeof caches !== 'undefined'
    && typeof Response !== 'undefined'
    && globalThis.isSecureContext !== false
}

async function ensureWorker(): Promise<boolean> {
  if (!workerAvailable()) return false
  if (!registration) {
    registration = navigator.serviceWorker.register(`${baseUrl}sw.js`, { scope: baseUrl })
      .then(async (reg) => {
        await navigator.serviceWorker.ready
        if (!navigator.serviceWorker.controller) {
          await new Promise<void>((resolve) => {
            const timer = window.setTimeout(resolve, 2000)
            navigator.serviceWorker.addEventListener('controllerchange', () => {
              window.clearTimeout(timer)
              resolve()
            }, { once: true })
          })
        }
        return reg
      })
      .catch((e): ServiceWorkerRegistration | null => {
        console.warn('ocreader: section service worker not available', e)
        return null
      })
  }
  return (await registration) !== null && !!navigator.serviceWorker.controller
}

export async function publishSection(text: string, type: string, csp?: string): Promise<string | null> {
  if (!(await ensureWorker())) return null
  try {
    counter += 1
    const id = `${Date.now().toString(36)}-${counter.toString(36)}`
    const url = new URL(`${baseUrl}__section/${id}.xhtml`).href
    const cache = await caches.open(CACHE_NAME)
    const html = /xhtml|xml/i.test(type) ? text.replace(/^\s*<\?xml[^>]*\?>\s*/i, '') : text
    const headers: Record<string, string> = { 'Content-Type': 'text/html; charset=utf-8' }
    if (csp) headers['Content-Security-Policy'] = csp
    await cache.put(url, new Response(html, { headers }))
    return url
  } catch (e) {
    console.warn('ocreader: could not publish the section document', e)
    return null
  }
}

export function releaseSection(url: string | undefined): void {
  if (!url || url.startsWith('blob:') || typeof caches === 'undefined') return
  void caches.open(CACHE_NAME).then((cache) => cache.delete(url)).catch((): void => undefined)
}
