import type { ReaderSettings } from './types'

export interface ReaderPalette {
  bg: string
  fg: string
  link: string
}

export const READER_PALETTES: Record<'light' | 'sepia' | 'dark' | 'black', ReaderPalette> = {
  light: { bg: '#faf9f5', fg: '#141413', link: '#ac4f31' },
  sepia: { bg: '#f4ecd8', fg: '#5b4636', link: '#8a5a2b' },
  dark: { bg: '#1f1e1d', fg: '#d1cfc5', link: '#4ea9e8' },
  black: { bg: '#000000', fg: '#cfcfcf', link: '#79c0f2' }
}

export function prefersDark(): boolean {
  return typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: dark)').matches === true
}

export function resolveReaderTheme(theme: ReaderSettings['theme'], dark: boolean): Exclude<ReaderSettings['theme'], 'auto'> {
  if (theme === 'auto') return dark ? 'dark' : 'light'
  return theme
}

export function readerBackground(settings: ReaderSettings, dark: boolean): string {
  return READER_PALETTES[resolveReaderTheme(settings.theme, dark)].bg
}

function safeFont(name: string): string {
  return name.replace(/[^\w\s,'"-]/g, '')
}

function numberIn(value: number, min: number, max: number): number {
  if (!Number.isFinite(value) || value < min) return min
  return Math.round(Math.min(value, max) * 100) / 100
}

export function buildReaderCss(settings: ReaderSettings, dark: boolean): string {
  const resolved = resolveReaderTheme(settings.theme, dark)
  const palette = READER_PALETTES[resolved]
  const isDark = resolved === 'dark' || resolved === 'black'
  const rules: string[] = []
  rules.push(`html { color-scheme: ${isDark ? 'dark' : 'light'}; }`)
  rules.push(`html, body { background: ${palette.bg} !important; color: ${palette.fg} !important; }`)
  rules.push(`body * { color: inherit !important; }`)
  rules.push(`body *:not(img) { background-color: transparent !important; }`)
  rules.push(`a:link, a:visited { color: ${palette.link} !important; }`)
  rules.push('img, svg { max-width: 100%; height: auto; }')
  if (settings.fontSize && settings.fontSize !== 100) {
    rules.push(`html { font-size: ${Math.round(settings.fontSize)}% !important; }`)
  }
  if (settings.fontFamily && settings.fontFamily !== 'default') {
    rules.push(`html, body, p, li, blockquote, dd, div, span { font-family: ${safeFont(settings.fontFamily)} !important; }`)
  }
  if (settings.lineHeight) {
    rules.push(`p, li, blockquote, dd, div { line-height: ${numberIn(settings.lineHeight, 1, 3)} !important; }`)
  }
  if (settings.justify) rules.push('p, li, blockquote, dd { text-align: justify; }')
  if (settings.hyphenate) rules.push('p, li, blockquote, dd { -webkit-hyphens: auto !important; hyphens: auto !important; }')
  if (settings.paragraphSpacing > 0) rules.push(`p { margin-top: ${numberIn(settings.paragraphSpacing, 0, 4)}em !important; margin-bottom: ${numberIn(settings.paragraphSpacing, 0, 4)}em !important; }`)
  if (settings.textIndent > 0) rules.push(`p { text-indent: ${numberIn(settings.textIndent, 0, 4)}em !important; }`)
  if (settings.wordSpacing) rules.push(`body, body * { word-spacing: ${numberIn(settings.wordSpacing, 0, 16)}px !important; }`)
  if (settings.letterSpacing) rules.push(`body, body * { letter-spacing: ${numberIn(settings.letterSpacing, 0, 8)}px !important; }`)
  if (isDark && settings.darkImages && settings.darkImages !== 'none') {
    rules.push(`img, svg image { filter: ${settings.darkImages === 'invert' ? 'invert(1) hue-rotate(180deg)' : 'brightness(0.72)'} !important; }`)
  }
  return rules.join('\n')
}
