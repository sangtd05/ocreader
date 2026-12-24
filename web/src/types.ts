export interface Book {
  id: number
  key: string
  title: string
  author: string
  authors: string[]
  series: string
  series_index: number | null
  publisher: string
  language: string
  description: string
  isbn: string
  published_at: string
  tags: string[]
  rating: number | null
  extracted: boolean
  filename: string
  has_cover: boolean
  size_bytes: number
  mtime: number
  progress: number
  chapter: string
  cfi: string
  updated_at: number
}

export interface BookInput {
  key: string
  filename: string
  size: number
  mtime: number
}

export interface MetaPatch {
  title?: string
  authors?: string[]
  series?: string
  series_index?: number
  publisher?: string
  language?: string
  description?: string
  isbn?: string
  published_at?: string
  tags?: string[]
  rating?: number | null
  cover?: string
}

export interface Progress {
  cfi: string
  percentage: number
  chapter: string
  page: string
  updated_at: number
}

export interface Bookmark {
  id: string
  key: string
  cfi: string
  percentage: number
  label: string
  created_at: number
}

export interface Annotation {
  id: string
  key: string
  cfi: string
  text: string
  note: string
  color: string
  created_at: number
  updated_at: number
}

export interface ReaderState {
  progress: Progress | null
  bookmarks: Bookmark[]
  annotations: Annotation[]
}

export interface ReaderSettings {
  theme: 'auto' | 'light' | 'sepia' | 'dark' | 'black'
  fontSize: number
  fontFamily: string
  lineHeight: number
  margin: number
  gap: number
  flow: 'paginated' | 'scrolled'
  maxColumns: 1 | 2
  justify: boolean
  hyphenate: boolean
  paragraphSpacing: number
  textIndent: number
  wordSpacing: number
  letterSpacing: number
  darkImages: 'none' | 'dim' | 'invert'
}

export const defaultReaderSettings: ReaderSettings = {
  theme: 'auto',
  fontSize: 110,
  fontFamily: 'default',
  lineHeight: 1.55,
  margin: 48,
  gap: 7,
  flow: 'paginated',
  maxColumns: 1,
  justify: false,
  hyphenate: false,
  paragraphSpacing: 0,
  textIndent: 0,
  wordSpacing: 0,
  letterSpacing: 0,
  darkImages: 'none'
}

export interface EpubFileInfo {
  key: string
  path: string
  name: string
  size: number
  mtime: number
  etag?: string
}

export interface ExtractedEpub {
  title?: string
  authors?: string[]
  series?: string
  series_index?: number
  publisher?: string
  language?: string
  description?: string
  isbn?: string
  published_at?: string
  tags?: string[]
  cover?: string
}
