import type { ExtractedEpub } from './types'

function textValue(value: unknown): string {
  if (typeof value === 'string') return value.trim()
  if (typeof value === 'number') return String(value)
  if (Array.isArray(value)) return value.map(textValue).filter(Boolean).join(', ')
  if (value && typeof value === 'object') {
    const obj = value as Record<string, unknown>
    if ('name' in obj) return textValue(obj.name)
    if ('value' in obj) return textValue(obj.value)
    for (const v of Object.values(obj)) {
      const text = textValue(v)
      if (text) return text
    }
  }
  return ''
}

function names(value: unknown): string[] {
  const list = Array.isArray(value) ? value : value ? [value] : []
  const out: string[] = []
  for (const item of list) {
    let name = ''
    if (typeof item === 'string') name = item.trim()
    else if (item && typeof item === 'object') {
      const obj = item as Record<string, unknown>
      name = textValue(obj.name ?? obj.value ?? obj)
    }
    if (name) {
      for (const part of name.includes(';') ? name.split(';').map((x) => x.trim()) : [name]) {
        if (part && !out.some((x) => x.toLowerCase() === part.toLowerCase())) out.push(part)
      }
    }
  }
  return out
}

function plainText(html: unknown): string {
  if (typeof html !== 'string') return ''
  const trimmed = html.trim()
  if (!trimmed) return ''
  try {
    const doc = new DOMParser().parseFromString(trimmed, 'text/html')
    doc.querySelectorAll('script, style').forEach((el) => el.remove())
    const blocks: string[] = []
    const walk = (node: Node) => {
      if (node.nodeType === Node.TEXT_NODE) {
        const text = (node.textContent || '').replace(/\s+/g, ' ')
        if (text.trim()) blocks.push(text)
        return
      }
      if (node.nodeType !== Node.ELEMENT_NODE) return
      const tag = (node as Element).tagName.toLowerCase()
      if (tag === 'br' || tag === 'p' || tag === 'div' || tag === 'li' || /^h[1-6]$/.test(tag)) blocks.push('\n')
      node.childNodes.forEach(walk)
      if (tag === 'p' || tag === 'div' || tag === 'li' || /^h[1-6]$/.test(tag)) blocks.push('\n')
    }
    doc.body.childNodes.forEach(walk)
    return blocks.join('')
      .replace(/[ \t]+\n/g, '\n')
      .replace(/\n[ \t]+/g, '\n')
      .replace(/\n{3,}/g, '\n\n')
      .replace(/^\n+|\n+$/g, '')
      .trim()
  } catch {
    return trimmed.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim()
  }
}

function isbnOf(meta: Record<string, unknown>): string {
  const candidates: unknown[] = []
  if (meta.identifier !== undefined) candidates.push(meta.identifier)
  if (Array.isArray(meta.altIdentifier)) candidates.push(...(meta.altIdentifier as unknown[]))
  for (const raw of candidates) {
    if (typeof raw === 'string') {
      const text = raw.trim()
      if (/isbn/i.test(text)) return text.replace(/^urn:isbn:/i, '').replace(/^isbn:/i, '').trim()
      const digits = text.replace(/[^0-9Xx]/g, '')
      if (/^(97[89])?\d{9}[\dXx]$/.test(digits)) return digits
    } else if (raw && typeof raw === 'object') {
      const obj = raw as Record<string, unknown>
      const scheme = String(obj.scheme || '').toLowerCase()
      const value = String(obj.value || '').trim()
      if ((scheme === 'isbn' || /isbn/i.test(value)) && value) return value.replace(/^urn:isbn:/i, '').trim()
    }
  }
  return ''
}

async function blobToDataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result || ''))
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(blob)
  })
}

async function shrinkCover(blob: Blob): Promise<string> {
  if (!blob.size) return ''
  try {
    const bitmap = await createImageBitmap(blob)
    const maxWidth = 480
    const maxHeight = 720
    const scale = Math.min(1, maxWidth / bitmap.width, maxHeight / bitmap.height)
    const width = Math.max(1, Math.round(bitmap.width * scale))
    const height = Math.max(1, Math.round(bitmap.height * scale))
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d')
    if (!ctx) return blobToDataUrl(blob)
    ctx.drawImage(bitmap, 0, 0, width, height)
    bitmap.close()
    return canvas.toDataURL('image/jpeg', 0.84)
  } catch {
    return blobToDataUrl(blob)
  }
}

export async function extractEpubMetadata(file: File): Promise<ExtractedEpub> {
  const { makeBook } = await import('./vendor/foliate-js/view.js')
  const book = await makeBook(file)
  const metadata = ((book as { metadata?: Record<string, unknown> }).metadata || {}) as Record<string, unknown>
  const out: ExtractedEpub = {}
  const title = textValue(metadata.title)
  if (title) out.title = title
  const authors = names(metadata.author)
  if (authors.length) out.authors = authors
  const language = names(metadata.language).join(', ')
  if (language) out.language = language
  const publisher = names(metadata.publisher).join(', ')
  if (publisher) out.publisher = publisher
  const description = plainText(metadata.description)
  if (description) out.description = description.slice(0, 20000)
  const isbn = isbnOf(metadata)
  if (isbn) out.isbn = isbn
  const published = textValue(metadata.published)
  if (published) out.published_at = published
  const subjects = names(metadata.subject)
  if (subjects.length) out.tags = subjects.slice(0, 50)
  const belongs = metadata.belongsTo as { series?: unknown; collection?: unknown } | undefined
  const rawSeries = belongs?.series ?? (metadata as { series?: unknown }).series ?? belongs?.collection
  const seriesList = Array.isArray(rawSeries) ? rawSeries : rawSeries ? [rawSeries] : []
  const firstSeries = seriesList[0] as { name?: unknown; position?: unknown } | string | undefined
  if (firstSeries) {
    const seriesName = typeof firstSeries === 'string' ? firstSeries.trim() : textValue(firstSeries.name)
    if (seriesName) out.series = seriesName
    if (typeof firstSeries === 'object' && firstSeries) {
      const pos = typeof firstSeries.position === 'number' ? firstSeries.position : Number(textValue(firstSeries.position))
      if (Number.isFinite(pos) && pos > 0) out.series_index = pos
    }
  }
  try {
    const coverBlob = await (book as { getCover?: () => Promise<Blob | null> }).getCover?.()
    if (coverBlob && coverBlob.size) out.cover = await shrinkCover(coverBlob)
  } catch {
    // cover is optional
  }
  try {
    ;(book as { destroy?: () => void }).destroy?.()
  } catch {
    // ignore
  }
  return out
}

export function patchFromExtracted(meta: ExtractedEpub): Record<string, unknown> {
  const patch: Record<string, unknown> = {}
  if (meta.title) patch.title = meta.title
  if (meta.authors?.length) patch.authors = meta.authors
  if (meta.series) patch.series = meta.series
  if (meta.series_index) patch.series_index = meta.series_index
  if (meta.publisher) patch.publisher = meta.publisher
  if (meta.language) patch.language = meta.language
  if (meta.description) patch.description = meta.description
  if (meta.isbn) patch.isbn = meta.isbn
  if (meta.published_at) patch.published_at = meta.published_at
  if (meta.tags?.length) patch.tags = meta.tags
  if (meta.cover) patch.cover = meta.cover
  return patch
}
