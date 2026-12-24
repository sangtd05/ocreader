import type { Annotation, Book, BookInput, Bookmark, MetaPatch, ReaderSettings, ReaderState } from './types'

export interface ApiTransport {
  get(path: string, params?: Record<string, string | number | boolean | undefined>): Promise<any>
  post(path: string, body: unknown): Promise<any>
  put(path: string, body: unknown): Promise<any>
  del(path: string, params?: Record<string, string | number | boolean | undefined>): Promise<any>
  getBlob(path: string): Promise<Blob>
}

export interface ReaderApi {
  books: {
    list: () => Promise<{ books: Book[] }>
    sync: (books: BookInput[]) => Promise<{ books: Book[] }>
    meta: (key: string, patch: MetaPatch) => Promise<{ book: Book }>
    cover: (id: number) => Promise<Blob>
    remove: (key: string) => Promise<void>
  }
  readerTicket: {
    create: () => Promise<{ ticket: string; expires_in: number }>
  }
  reader: (key: string) => Promise<ReaderState>
  progress: {
    save: (payload: { key: string; cfi: string; percentage: number; chapter: string; page?: string }) => Promise<{ progress: unknown }>
  }
  bookmarks: {
    add: (payload: { key: string; cfi: string; percentage: number; label: string }) => Promise<{ bookmark: Bookmark }>
    remove: (id: string) => Promise<void>
  }
  annotations: {
    add: (payload: { key: string; cfi: string; text: string; note: string; color: string }) => Promise<{ annotation: Annotation }>
    update: (id: string, payload: { note?: string; color?: string }) => Promise<{ annotation: Annotation }>
    remove: (id: string) => Promise<void>
  }
  settings: {
    get: () => Promise<Record<string, unknown>>
    put: (values: Record<string, unknown>) => Promise<Record<string, unknown>>
    getReader: () => Promise<Partial<ReaderSettings>>
    putReader: (settings: ReaderSettings) => Promise<void>
  }
}

export function createReaderApi(t: ApiTransport): ReaderApi {
  const settings = {
    get: (): Promise<Record<string, unknown>> => t.get('/settings'),
    put: (values: Record<string, unknown>): Promise<Record<string, unknown>> => t.put('/settings', values),
    getReader: async (): Promise<Partial<ReaderSettings>> => {
      const all = await t.get('/settings')
      const raw = all?.reader_settings
      return raw && typeof raw === 'object' ? (raw as Partial<ReaderSettings>) : {}
    },
    putReader: async (value: ReaderSettings): Promise<void> => {
      await t.put('/settings', { reader_settings: value })
    }
  }
  return {
    books: {
      list: (): Promise<{ books: Book[] }> => t.get('/books'),
      sync: (books: BookInput[]): Promise<{ books: Book[] }> => t.post('/books/sync', { books }),
      meta: (key: string, patch: MetaPatch): Promise<{ book: Book }> => t.put('/books/meta', { key, ...patch }),
      cover: (id: number): Promise<Blob> => t.getBlob(`/books/${id}/cover`),
      remove: (key: string): Promise<void> => t.del('/books', { key })
    },
    readerTicket: {
      create: (): Promise<{ ticket: string; expires_in: number }> => t.post('/reader-ticket', {})
    },
    reader: (key: string): Promise<ReaderState> => t.get('/reader', { key }),
    progress: {
      save: (payload: { key: string; cfi: string; percentage: number; chapter: string; page?: string }): Promise<{ progress: unknown }> => t.put('/progress', payload)
    },
    bookmarks: {
      add: (payload: { key: string; cfi: string; percentage: number; label: string }): Promise<{ bookmark: Bookmark }> => t.post('/bookmarks', payload),
      remove: (id: string): Promise<void> => t.del(`/bookmarks/${encodeURIComponent(id)}`)
    },
    annotations: {
      add: (payload: { key: string; cfi: string; text: string; note: string; color: string }): Promise<{ annotation: Annotation }> => t.post('/annotations', payload),
      update: (id: string, payload: { note?: string; color?: string }): Promise<{ annotation: Annotation }> => t.put(`/annotations/${encodeURIComponent(id)}`, payload),
      remove: (id: string): Promise<void> => t.del(`/annotations/${encodeURIComponent(id)}`)
    },
    settings
  }
}

export function apiError(e: unknown): string {
  const err = e as { response?: { data?: { error?: string } }; message?: string }
  return err?.response?.data?.error || err?.message || String(e)
}
