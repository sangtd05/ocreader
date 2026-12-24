import { configureSectionServing, publishSection, releaseSection } from './sectionServing'

export const SECTION_CSP = "default-src 'none'; img-src blob: data:; media-src blob: data:; style-src blob: 'unsafe-inline'; font-src blob: data:; script-src 'none'; base-uri 'none'; form-action 'none'; frame-src 'none'; object-src 'none'"

const vendorGlobals = globalThis as unknown as { __EBOOKREADER_SANDBOX?: string; __EBOOKREADER_CSP?: string }
vendorGlobals.__EBOOKREADER_SANDBOX = 'allow-same-origin allow-scripts'
vendorGlobals.__EBOOKREADER_CSP = SECTION_CSP

configureSectionServing(new URL('./', window.location.href).href)

const DROP_TAGS = new Set(['script', 'iframe', 'frame', 'frameset', 'embed', 'object', 'applet', 'portal', 'base'])
const URL_ATTRS = new Set(['href', 'src', 'action', 'formaction', 'data', 'srcdoc'])

function injectCsp(html: string): string {
  const doc = new DOMParser().parseFromString(html, 'text/html')
  const root = doc.documentElement
  if (!root) return `<!DOCTYPE html><html><head><meta http-equiv="Content-Security-Policy" content="${SECTION_CSP}"></head><body></body></html>`
  for (const node of Array.from(doc.childNodes)) {
    if (node.nodeType === Node.PROCESSING_INSTRUCTION_NODE) node.remove()
  }
  for (const el of Array.from(doc.querySelectorAll('*'))) {
    const tag = el.localName.toLowerCase()
    if (DROP_TAGS.has(tag) || (tag === 'meta' && el.hasAttribute('http-equiv')) || ((tag === 'set' || tag.startsWith('animate')) && /href|^on/i.test(el.getAttribute('attributeName') || ''))) {
      el.remove()
      continue
    }
    for (const attr of Array.from(el.attributes)) {
      const name = attr.localName.toLowerCase()
      const value = attr.value.replace(/[\s\u0000-\u001f]/g, '').toLowerCase()
      if (name.startsWith('on') || (URL_ATTRS.has(name) && /^(javascript|vbscript):|^data:(text\/html|application\/xhtml)/.test(value))) {
        el.removeAttributeNode(attr)
      }
    }
  }
  let head = root.querySelector('head')
  if (!head) {
    head = doc.createElement('head')
    root.insertBefore(head, root.firstChild)
  }
  const meta = doc.createElement('meta')
  meta.setAttribute('http-equiv', 'Content-Security-Policy')
  meta.setAttribute('content', SECTION_CSP)
  head.insertBefore(meta, head.firstChild)
  return `<!DOCTYPE html>\n${root.outerHTML}`
}

async function rewrite(url: string): Promise<string> {
  const res = await fetch(url)
  const blob = await res.blob()
  const type = blob.type.toLowerCase()
  if (/^(image|audio|video)\//i.test(type) && !type.includes('svg')) return url
  if (!type || type.includes('html') || type.includes('xml')) {
    const out = injectCsp(await blob.text())
    const served = await publishSection(out, 'text/html', SECTION_CSP)
    if (served) return served
    return URL.createObjectURL(new Blob([out], { type: 'text/html' }))
  }
  return url
}

export function hardenBook(book: unknown): void {
  const target = book as {
    sections?: Array<{ load?: () => Promise<unknown>; unload?: () => void }>
    transformTarget?: EventTarget
  }
  target.transformTarget?.addEventListener('load', ((e: CustomEvent<{ isScript?: boolean; allow?: unknown }>) => {
    if (e.detail?.isScript) e.detail.allow = false
  }) as EventListener)
  for (const section of target.sections || []) {
    const origLoad = section.load?.bind(section)
    const origUnload = section.unload?.bind(section)
    if (!origLoad) continue
    let mine: string[] = []
    section.load = async () => {
      const result = await origLoad()
      const src = typeof result === 'string' ? result : (result as { src?: string } | null)?.src
      if (!src) return result
      let safe = src
      try {
        safe = await rewrite(src)
      } catch {
        safe = src
      }
      if (safe !== src) mine.push(safe)
      return typeof result === 'string' ? safe : { ...(result as object), src: safe }
    }
    section.unload = () => {
      origUnload?.()
      for (const url of mine) {
        releaseSection(url)
        if (url.startsWith('blob:')) URL.revokeObjectURL(url)
      }
      mine = []
    }
  }
}
