<template>
  <div ref="rootEl" class="reader-root" :style="{ '--reader-bg': stageBackground }">
    <header class="reader-bar">
      <button class="r-icon-btn" title="Back to library" :disabled="loading" @click="closeReader"><ArrowLeft :size="19" /></button>
      <button class="r-icon-btn" title="Table of contents" :disabled="!ready" @click="openPanel('toc')"><List :size="19" /></button>
      <div class="reader-heading">
        <strong :title="displayTitle">{{ displayTitle }}</strong>
        <span v-if="currentChapter" :title="currentChapter">{{ currentChapter }}</span>
      </div>
      <button class="r-icon-btn" :class="{ active: isBookmarked }" :title="isBookmarked ? 'Remove bookmark' : 'Bookmark this page'" :disabled="!ready" @click="toggleBookmark">
        <BookmarkCheck v-if="isBookmarked" :size="18" />
        <BookmarkIcon v-else :size="18" />
      </button>
      <button class="r-icon-btn" title="Bookmarks, highlights & notes" :disabled="!ready" @click="openPanel('notes')"><Highlighter :size="18" /></button>
      <button class="r-icon-btn" title="Search in book" :disabled="!ready" @click="openPanel('search')"><Search :size="18" /></button>
      <button class="r-icon-btn" title="Reader settings" @click="openPanel('settings')"><Settings :size="18" /></button>
      <button class="r-icon-btn" :title="isFullscreen ? 'Exit fullscreen' : 'Fullscreen'" @click="toggleFullscreen">
        <Minimize v-if="isFullscreen" :size="18" />
        <Maximize v-else :size="18" />
      </button>
    </header>

    <div class="reader-body">
      <div ref="stageEl" class="reader-stage" @click.self="onStageClick" />
      <div v-if="loading" class="reader-overlay">
        <Loader2 :size="30" class="spin" />
        <span>Opening book…</span>
      </div>
      <div v-else-if="error" class="reader-overlay reader-error">
        <strong>Could not open this book</strong>
        <span>{{ error }}</span>
        <button class="r-btn" @click="closeReader">Back to library</button>
      </div>
    </div>

    <footer class="reader-bar reader-foot">
      <input
        class="reader-seek"
        type="range"
        min="0"
        max="1000"
        :value="Math.round(percentage * 1000)"
        aria-label="Reading progress"
        :disabled="!ready"
        @change="seek"
      >
      <span class="reader-percent">{{ Math.round(percentage * 100) }}%</span>
      <span class="reader-foot-chapter">{{ currentChapter }}</span>
    </footer>

    <div v-if="panel" class="reader-panel-backdrop" @click.self="panel = ''">
      <aside class="reader-panel">
        <div class="panel-head">
          <div v-if="panel !== 'settings'" class="panel-tabs">
            <button :class="{ active: panel === 'toc' }" @click="panel = 'toc'">Contents</button>
            <button :class="{ active: panel === 'notes' }" @click="panel = 'notes'">Notes</button>
            <button :class="{ active: panel === 'search' }" @click="panel = 'search'">Search</button>
          </div>
          <strong v-else>Reader settings</strong>
          <button class="r-icon-btn" title="Close panel" @click="panel = ''"><X :size="18" /></button>
        </div>

        <div v-if="panel === 'toc'" class="panel-body">
          <button
            v-for="(item, idx) in flatToc"
            :key="idx"
            class="toc-row"
            :class="{ active: activeHref && (item.href === activeHref || activeHref.startsWith(item.href.split('#')[0])) }"
            :style="{ paddingLeft: `${12 + item.depth * 16}px` }"
            @click="goToTarget(item.href)"
          >
            {{ item.label || '(untitled)' }}
          </button>
          <p v-if="!flatToc.length" class="panel-empty">This book has no table of contents.</p>
        </div>

        <div v-else-if="panel === 'notes'" class="panel-body">
          <h4>Bookmarks</h4>
          <div v-if="!bookmarks.length" class="panel-empty">No bookmarks yet.</div>
          <div v-for="bm in bookmarks" :key="bm.id" class="note-row">
            <button class="note-main" @click="goToTarget(bm.cfi)">
              <strong>{{ bm.label || 'Bookmark' }}</strong>
              <span>{{ Math.round(bm.percentage * 100) }}%</span>
            </button>
            <button class="r-icon-btn small" title="Remove bookmark" @click="removeBookmark(bm)"><Trash2 :size="14" /></button>
          </div>
          <h4>Highlights & notes</h4>
          <div v-if="!annotations.length" class="panel-empty">Select text in the book to add a highlight.</div>
          <div v-for="a in annotations" :key="a.id" class="note-row annotation-row">
            <span class="anno-dot" :style="{ background: highlightColor(a.color) }" />
            <button class="note-main" @click="goToTarget(a.cfi)">
              <span class="anno-quote">{{ a.text }}</span>
              <em v-if="a.note">{{ a.note }}</em>
            </button>
            <button class="r-icon-btn small" title="Edit note" @click="editAnnotation(a)"><Pencil :size="14" /></button>
            <button class="r-icon-btn small" title="Delete highlight" @click="deleteAnnotation(a)"><Trash2 :size="14" /></button>
          </div>
        </div>

        <div v-else-if="panel === 'search'" class="panel-body">
          <form class="search-form" @submit.prevent="runSearch">
            <input ref="searchInputEl" v-model="searchQuery" type="search" placeholder="Search in book…" aria-label="Search in book">
            <button class="r-btn" type="submit" :disabled="searching">Search</button>
          </form>
          <div v-if="searching" class="panel-empty">Searching…</div>
          <div v-for="(group, gi) in searchGroups" :key="gi" class="search-group">
            <div class="search-group-label">{{ group.label }}</div>
            <button v-for="(hit, hi) in group.hits" :key="hi" class="search-hit" @click="goToTarget(hit.cfi)">
              <span>{{ hit.excerpt.pre }}<mark>{{ hit.excerpt.match }}</mark>{{ hit.excerpt.post }}</span>
            </button>
          </div>
          <p v-if="searched && !searching && !searchGroups.length" class="panel-empty">No results.</p>
        </div>

        <div v-else class="panel-body settings-body">
          <div class="setting-block">
            <span class="setting-label">Page theme</span>
            <div class="setting-row wrap">
              <button v-for="t in themeOptions" :key="t.id" class="r-chip" :class="{ active: settings.theme === t.id }" @click="settings.theme = t.id">{{ t.label }}</button>
            </div>
          </div>
          <label class="setting-block">
            <span class="setting-label">Font size: {{ settings.fontSize }}%</span>
            <input v-model.number="settings.fontSize" type="range" min="70" max="220" step="5">
          </label>
          <label class="setting-block">
            <span class="setting-label">Line height: {{ settings.lineHeight }}</span>
            <input v-model.number="settings.lineHeight" type="range" min="1.1" max="2.2" step="0.05">
          </label>
          <label class="setting-block">
            <span class="setting-label">Side margins: {{ settings.gap }}%</span>
            <input v-model.number="settings.gap" type="range" min="0" max="25" step="1">
          </label>
          <label class="setting-block">
            <span class="setting-label">Top/bottom margin: {{ settings.margin }}px</span>
            <input v-model.number="settings.margin" type="range" min="0" max="160" step="8">
          </label>
          <label class="setting-block">
            <span class="setting-label">Font</span>
            <select v-model="settings.fontFamily" class="r-select">
              <option value="default">Book default</option>
              <option value="Georgia, serif">Georgia</option>
              <option value="Palatino, 'Palatino Linotype', serif">Palatino</option>
              <option value="system-ui, sans-serif">Sans-serif</option>
              <option value="'Courier New', monospace">Monospace</option>
              <option value="'Fira Sans', sans-serif">Fira Sans</option>
            </select>
          </label>
          <div class="setting-block">
            <span class="setting-label">Layout</span>
            <div class="setting-row">
              <button class="r-chip" :class="{ active: settings.flow === 'paginated' }" @click="settings.flow = 'paginated'">Pages</button>
              <button class="r-chip" :class="{ active: settings.flow === 'scrolled' }" @click="settings.flow = 'scrolled'">Scroll</button>
            </div>
          </div>
          <div v-if="settings.flow === 'paginated'" class="setting-block">
            <span class="setting-label">Columns</span>
            <div class="setting-row">
              <button class="r-chip" :class="{ active: settings.maxColumns === 1 }" @click="settings.maxColumns = 1">1</button>
              <button class="r-chip" :class="{ active: settings.maxColumns === 2 }" @click="settings.maxColumns = 2">2</button>
            </div>
          </div>
          <div class="setting-block">
            <span class="setting-label">Text</span>
            <div class="setting-row wrap">
              <button class="r-chip" :class="{ active: settings.justify }" @click="settings.justify = !settings.justify">Justify</button>
              <button class="r-chip" :class="{ active: settings.hyphenate }" @click="settings.hyphenate = !settings.hyphenate">Hyphenate</button>
            </div>
          </div>
          <label class="setting-block">
            <span class="setting-label">Paragraph spacing: {{ settings.paragraphSpacing }}em</span>
            <input v-model.number="settings.paragraphSpacing" type="range" min="0" max="2" step="0.1">
          </label>
          <label class="setting-block">
            <span class="setting-label">First-line indent: {{ settings.textIndent }}em</span>
            <input v-model.number="settings.textIndent" type="range" min="0" max="3" step="0.1">
          </label>
          <label class="setting-block">
            <span class="setting-label">Dark theme images</span>
            <select v-model="settings.darkImages" class="r-select">
              <option value="none">Original</option>
              <option value="dim">Dim</option>
              <option value="invert">Invert</option>
            </select>
          </label>
          <button class="r-btn" @click="resetSettings">Reset to defaults</button>
        </div>
      </aside>
    </div>

    <div v-if="selection" class="selection-popup" :style="{ left: `${selection.x}px`, top: `${selection.y}px` }" @mousedown.prevent>
      <div class="selection-colors">
        <button v-for="c in highlightColors" :key="c.name" class="color-swatch" :style="{ background: c.value }" :title="`Highlight ${c.name}`" @click="addHighlight(c.name)" />
      </div>
      <button class="selection-action" title="Copy selection" @click="copySelection"><Copy :size="14" /> Copy</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ArrowLeft, Bookmark as BookmarkIcon, BookmarkCheck, Copy, Highlighter, List, Loader2, Maximize, Minimize, Pencil, Search, Settings, Trash2, X } from 'lucide-vue-next'
import { apiError, type ReaderApi } from './apiCore'
import { buildReaderCss, prefersDark, readerBackground } from './readerCss'
import { defaultReaderSettings, type Annotation, type Bookmark, type ReaderSettings } from './types'
import { hardenBook } from './secure'

const props = defineProps<{
  bookKey: string
  file: File
  filename: string
  title?: string
  author?: string
  api: ReaderApi
}>()

const emit = defineEmits<{
  close: []
  progress: [percentage: number, chapter: string]
}>()

const api = props.api
const rootEl = ref<HTMLElement | null>(null)
const stageEl = ref<HTMLElement | null>(null)
const searchInputEl = ref<HTMLInputElement | null>(null)
const loading = ref(true)
const ready = ref(false)
const error = ref('')
const panel = ref<'' | 'toc' | 'notes' | 'search' | 'settings'>('')
const settings = ref<ReaderSettings>({ ...defaultReaderSettings })
const bookTitle = ref('')
const bookAuthor = ref('')
const toc = ref<any[]>([])
const activeHref = ref('')
const percentage = ref(0)
const currentCfi = ref('')
const currentChapter = ref('')
const bookmarks = ref<Bookmark[]>([])
const annotations = ref<Annotation[]>([])
const currentCfiValue = ref('')
const selection = ref<{ cfi: string; text: string; x: number; y: number } | null>(null)
const searchQuery = ref('')
const searching = ref(false)
const searched = ref(false)
const searchGroups = ref<Array<{ label: string; hits: Array<{ cfi: string; excerpt: { pre: string; match: string; post: string } }> }>>([])
const isFullscreen = ref(false)
const darkMode = ref(prefersDark())

const themeOptions = [
  { id: 'auto', label: 'Auto' },
  { id: 'light', label: 'Light' },
  { id: 'sepia', label: 'Sepia' },
  { id: 'dark', label: 'Dark' },
  { id: 'black', label: 'Black' }
] as const

const highlightColors = [
  { name: 'yellow', value: '#ffe066' },
  { name: 'green', value: '#a9e34b' },
  { name: 'blue', value: '#74c0fc' },
  { name: 'pink', value: '#f783ac' },
  { name: 'purple', value: '#b197fc' }
]

let viewRef: any = null
let bookRef: any = null
let OverlayerClass: any = null
let mediaQuery: MediaQueryList | null = null
let progressTimer: number | undefined
let settingsTimer: number | undefined
let fullscreenHandler: (() => void) | null = null
let channel: BroadcastChannel | null = null
const boundDocs = new WeakSet<Document>()
const fullscreenKeyHandler = (e: KeyboardEvent) => onKeydown(e)

const displayTitle = computed(() => props.title || bookTitle.value || props.filename.replace(/\.epub$/i, ''))
const displayAuthor = computed(() => props.author || bookAuthor.value)
const stageBackground = computed(() => readerBackground(settings.value, darkMode.value))
const isBookmarked = computed(() => !!currentCfiValue.value && bookmarks.value.some((b) => b.cfi === currentCfiValue.value))

const flatToc = computed(() => {
  const out: Array<{ label: string; href: string; depth: number }> = []
  function walk(items: any[], depth: number) {
    for (const item of items || []) {
      out.push({ label: String(item.label || ''), href: String(item.href || ''), depth })
      if (item.subitems?.length) walk(item.subitems, depth + 1)
    }
  }
  walk(toc.value, 0)
  return out
})

function highlightColor(name: string): string {
  return highlightColors.find((c) => c.name === name)?.value || highlightColors[0].value
}

function applyStyles() {
  if (!viewRef?.renderer) return
  viewRef.renderer.setStyles?.(buildReaderCss(settings.value, darkMode.value))
}

function applyLayout() {
  const renderer = viewRef?.renderer
  if (!renderer) return
  renderer.setAttribute('flow', settings.value.flow === 'scrolled' ? 'scrolled' : 'paginated')
  renderer.setAttribute('max-column-count', String(settings.value.maxColumns))
  renderer.setAttribute('margin', `${settings.value.margin}px`)
  renderer.setAttribute('gap', `${settings.value.gap}%`)
  window.requestAnimationFrame(() => {
    try {
      renderer.resize?.()
    } catch {
      renderer.render?.()
    }
  })
}

function applyReaderSettings() {
  applyStyles()
  applyLayout()
}

function scheduleSettingsSave() {
  if (!ready.value) return
  if (settingsTimer) window.clearTimeout(settingsTimer)
  settingsTimer = window.setTimeout(() => {
    api.settings.putReader(settings.value).catch((): void => undefined)
  }, 500)
}

watch(settings, () => {
  applyReaderSettings()
  scheduleSettingsSave()
}, { deep: true })

function onRelocate(e: Event) {
  const detail = (e as CustomEvent).detail || {}
  if (typeof detail.cfi === 'string' && detail.cfi) {
    currentCfi.value = detail.cfi
    currentCfiValue.value = detail.cfi
  }
  if (typeof detail.fraction === 'number' && Number.isFinite(detail.fraction)) {
    percentage.value = Math.max(0, Math.min(1, detail.fraction))
  }
  const tocItem = detail.tocItem
  if (tocItem?.label) currentChapter.value = String(tocItem.label)
  activeHref.value = String(tocItem?.href || '')
  scheduleProgressSave()
  emit('progress', percentage.value, currentChapter.value)
}

function scheduleProgressSave() {
  if (!currentCfi.value) return
  if (progressTimer) window.clearTimeout(progressTimer)
  progressTimer = window.setTimeout(() => {
    void saveProgress()
  }, 900)
}

function broadcast(type: 'progress' | 'closed') {
  try {
    channel?.postMessage({
      type,
      key: props.bookKey,
      percentage: percentage.value,
      chapter: currentChapter.value,
      cfi: currentCfi.value,
      updated_at: Math.floor(Date.now() / 1000)
    })
  } catch {
    // ignore broadcast errors
  }
}

async function saveProgress() {
  if (!currentCfi.value) return
  try {
    await api.progress.save({
      key: props.bookKey,
      cfi: currentCfi.value,
      percentage: percentage.value,
      chapter: currentChapter.value
    })
    broadcast('progress')
  } catch {
    // ignore transient save errors, next relocation retries
  }
}

function onDrawAnnotation(e: Event) {
  const detail = (e as CustomEvent).detail
  const value = detail?.annotation?.value
  const ann = annotations.value.find((a) => a.cfi === value)
  if (!ann || !OverlayerClass) return
  const color = highlightColor(ann.color)
  detail.draw((rects: any, opts: any): any => OverlayerClass.highlight(rects, opts), { color })
}

async function drawAllAnnotations() {
  if (!viewRef) return
  for (const ann of annotations.value) {
    try {
      await viewRef.addAnnotation({ value: ann.cfi }, false)
    } catch {
      // annotation may point to a section not loaded yet; create-overlay draws it later
    }
  }
}

function bindDocument(doc: Document, index: number) {
  if (boundDocs.has(doc)) return
  boundDocs.add(doc)
  doc.addEventListener('mouseup', () => {
    window.setTimeout(() => showSelection(doc, index), 20)
  })
  doc.addEventListener('click', (e: MouseEvent) => {
    const target = e.target as HTMLElement | null
    if (target?.closest?.('a')) return
    const sel = doc.getSelection()
    if (sel && sel.type === 'Range' && !sel.isCollapsed) return
    selection.value = null
    const width = doc.documentElement.clientWidth || 1
    const x = e.clientX / width
    if (x < 0.22) void prevPage()
    else if (x > 0.78) void nextPage()
  })
}

function showSelection(doc: Document, index: number) {
  const sel = doc.getSelection()
  if (!sel || sel.isCollapsed || sel.rangeCount === 0 || !viewRef) {
    selection.value = null
    return
  }
  const text = sel.toString().trim()
  if (!text) {
    selection.value = null
    return
  }
  try {
    const range = sel.getRangeAt(0)
    const cfi = viewRef.getCFI(index, range)
    if (!cfi) return
    const rect = range.getBoundingClientRect()
    const frame = doc.defaultView?.frameElement as HTMLElement | null
    const frameRect = frame?.getBoundingClientRect() || stageEl.value?.getBoundingClientRect()
    const baseLeft = frameRect?.left || 0
    const baseTop = frameRect?.top || 0
    const x = Math.max(8, Math.min(window.innerWidth - 250, baseLeft + rect.left))
    const y = Math.max(8, Math.min(window.innerHeight - 70, baseTop + rect.bottom + 8))
    selection.value = { cfi, text: text.slice(0, 4000), x, y }
  } catch {
    selection.value = null
  }
}

async function copySelection() {
  if (!selection.value) return
  try {
    await navigator.clipboard.writeText(selection.value.text)
  } catch {
    // clipboard may be unavailable
  }
  selection.value = null
  viewRef?.deselect?.()
}

async function addHighlight(color: string) {
  if (!selection.value) return
  const current = selection.value
  selection.value = null
  try {
    const res = await api.annotations.add({
      key: props.bookKey,
      cfi: current.cfi,
      text: current.text,
      note: '',
      color
    })
    annotations.value = [res.annotation, ...annotations.value]
    viewRef?.deselect?.()
    try {
      await viewRef?.addAnnotation({ value: res.annotation.cfi }, false)
    } catch {
      // ignore
    }
  } catch (e) {
    error.value = apiError(e)
  }
}

async function editAnnotation(ann: Annotation) {
  const next = window.prompt('Note for this highlight', ann.note || '')
  if (next === null) return
  try {
    const res = await api.annotations.update(ann.id, { note: next })
    const idx = annotations.value.findIndex((a) => a.id === ann.id)
    if (idx >= 0) annotations.value[idx] = res.annotation
  } catch {
    // ignore
  }
}

async function deleteAnnotation(ann: Annotation) {
  try {
    await api.annotations.remove(ann.id)
    annotations.value = annotations.value.filter((a) => a.id !== ann.id)
    try {
      await viewRef?.deleteAnnotation({ value: ann.cfi })
    } catch {
      // ignore
    }
  } catch {
    // ignore
  }
}

async function toggleBookmark() {
  if (!currentCfiValue.value) return
  const existing = bookmarks.value.find((b) => b.cfi === currentCfiValue.value)
  if (existing) {
    await removeBookmark(existing)
    return
  }
  try {
    const label = currentChapter.value || `${Math.round(percentage.value * 100)}%`
    const res = await api.bookmarks.add({
      key: props.bookKey,
      cfi: currentCfiValue.value,
      percentage: percentage.value,
      label
    })
    bookmarks.value = [res.bookmark, ...bookmarks.value]
  } catch {
    // ignore
  }
}

async function removeBookmark(bm: Bookmark) {
  try {
    await api.bookmarks.remove(bm.id)
    bookmarks.value = bookmarks.value.filter((b) => b.id !== bm.id)
  } catch {
    // ignore
  }
}

async function goToTarget(target: string) {
  if (!target || !viewRef) return
  try {
    await viewRef.goTo(target)
    if (panel.value && panel.value !== 'settings') panel.value = ''
    selection.value = null
  } catch {
    // ignore invalid target
  }
}

function goToHref(href: string) {
  void goToTarget(href)
}

async function runSearch() {
  const query = searchQuery.value.trim()
  if (!query || !viewRef) return
  searching.value = true
  searched.value = false
  searchGroups.value = []
  viewRef.clearSearch?.()
  try {
    for await (const result of viewRef.search({ query })) {
      if (result?.subitems) {
        searchGroups.value = [...searchGroups.value, {
          label: String(result.label || ''),
          hits: result.subitems.map((hit: any) => ({ cfi: String(hit.cfi || ''), excerpt: hit.excerpt || { pre: '', match: '', post: '' } }))
        }]
      }
    }
  } catch {
    searchGroups.value = []
  } finally {
    searching.value = false
    searched.value = true
  }
}

async function seek(e: Event) {
  const frac = Number((e.target as HTMLInputElement).value) / 1000
  if (!viewRef || !Number.isFinite(frac)) return
  try {
    await viewRef.goToFraction(frac)
  } catch {
    // ignore
  }
}

async function prevPage() {
  try {
    await viewRef?.prev()
  } catch {
    // ignore
  }
}

async function nextPage() {
  try {
    await viewRef?.next()
  } catch {
    // ignore
  }
}

function onStageClick() {
  selection.value = null
}

function openPanel(next: '' | 'toc' | 'notes' | 'search' | 'settings') {
  panel.value = panel.value === next ? '' : next
  selection.value = null
  if (panel.value === 'search') {
    void nextTick(() => searchInputEl.value?.focus())
  }
}

function toggleFullscreen() {
  const root = rootEl.value
  if (!root) return
  if (document.fullscreenElement) {
    void document.exitFullscreen?.()
  } else {
    void root.requestFullscreen?.().catch((): void => undefined)
  }
}

function onFullscreenChange() {
  isFullscreen.value = !!rootEl.value && document.fullscreenElement === rootEl.value
}

function resetSettings() {
  settings.value = { ...defaultReaderSettings }
}

async function closeReader() {
  if (progressTimer) window.clearTimeout(progressTimer)
  await saveProgress()
  broadcast('closed')
  emit('close')
}

function onKeydown(e: KeyboardEvent) {
  const target = e.target as HTMLElement | null
  if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable)) {
    if (e.key === 'Escape') (target as HTMLElement).blur()
    return
  }
  if (e.key === 'Escape') {
    if (selection.value) selection.value = null
    else if (panel.value) panel.value = ''
    else closeReader()
    return
  }
  if (panel.value) return
  if (e.key === 'ArrowLeft' || e.key === 'PageUp') {
    e.preventDefault()
    void prevPage()
  } else if (e.key === 'ArrowRight' || e.key === 'PageDown' || e.key === ' ') {
    e.preventDefault()
    void nextPage()
  } else if (e.key === 't' || e.key === 'T') {
    openPanel('toc')
  } else if (e.key === 'f' || e.key === 'F') {
    toggleFullscreen()
  }
}

async function openBook() {
  loading.value = true
  error.value = ''
  try {
    const [savedSettings, state, viewModule, overlayModule] = await Promise.all([
      api.settings.getReader(),
      api.reader(props.bookKey),
      import('./vendor/foliate-js/view.js'),
      import('./vendor/foliate-js/overlayer.js')
    ])
    OverlayerClass = overlayModule.Overlayer
    settings.value = { ...defaultReaderSettings, ...savedSettings }
    bookmarks.value = state.bookmarks || []
    annotations.value = state.annotations || []
    if (state.progress) {
      percentage.value = state.progress.percentage || 0
      currentCfi.value = state.progress.cfi || ''
      currentCfiValue.value = state.progress.cfi || ''
      currentChapter.value = state.progress.chapter || ''
    }
    const book = await viewModule.makeBook(props.file)
    bookRef = book
    hardenBook(book)
    const meta = book.metadata || {}
    const rawTitle = meta.title
    bookTitle.value = typeof rawTitle === 'string' ? rawTitle : Array.isArray(rawTitle) ? String(rawTitle[0] || '') : ''
    const rawAuthor = meta.author
    const list = Array.isArray(rawAuthor) ? rawAuthor : rawAuthor ? [rawAuthor] : []
    bookAuthor.value = list.map((a: any) => typeof a === 'string' ? a : String(a?.name || '')).filter(Boolean).join(', ')
    toc.value = Array.isArray(book.toc) ? book.toc : []

    const view = document.createElement('foliate-view') as any
    view.style.cssText = 'display:block;width:100%;height:100%;'
    viewRef = view
    view.addEventListener('relocate', onRelocate)
    view.addEventListener('load', (e: Event) => {
      const detail = (e as CustomEvent).detail
      if (detail?.doc) bindDocument(detail.doc, detail.index ?? 0)
    })
    view.addEventListener('draw-annotation', onDrawAnnotation)
    view.addEventListener('create-overlay', () => {
      void drawAllAnnotations()
    })
    view.addEventListener('external-link', (e: Event) => {
      e.preventDefault()
    })
    stageEl.value?.appendChild(view)
    await view.open(book)
    applyReaderSettings()
    await nextTick()
    const initial = currentCfi.value
    let opened = false
    if (initial) {
      try {
        await view.init({ lastLocation: initial })
        opened = true
      } catch {
        opened = false
      }
    }
    if (!opened) {
      await view.init({ showTextStart: false })
    }
    applyReaderSettings()
    ready.value = true
    loading.value = false
    window.setTimeout(() => {
      void drawAllAnnotations()
    }, 100)
  } catch (e) {
    loading.value = false
    ready.value = false
    error.value = e instanceof Error ? e.message : String(e)
  }
}

onMounted(async () => {
  channel = new BroadcastChannel('ocbooks')
  mediaQuery = window.matchMedia?.('(prefers-color-scheme: dark)') || null
  if (mediaQuery) {
    const onChange = (e: MediaQueryListEvent) => {
      darkMode.value = e.matches
      applyStyles()
    }
    mediaQuery.addEventListener?.('change', onChange)
    mediaQueryCleanup = () => mediaQuery?.removeEventListener?.('change', onChange)
  }
  window.addEventListener('keydown', fullscreenKeyHandler)
  fullscreenHandler = onFullscreenChange
  document.addEventListener('fullscreenchange', fullscreenHandler)
  await openBook()
})

let mediaQueryCleanup: (() => void) | null = null

onBeforeUnmount(() => {
  if (progressTimer) window.clearTimeout(progressTimer)
  if (settingsTimer) window.clearTimeout(settingsTimer)
  window.removeEventListener('keydown', fullscreenKeyHandler)
  channel?.close()
  channel = null
  if (fullscreenHandler) document.removeEventListener('fullscreenchange', fullscreenHandler)
  mediaQueryCleanup?.()
  try {
    viewRef?.close?.()
  } catch {
    // ignore
  }
  try {
    bookRef?.destroy?.()
  } catch {
    // ignore
  }
  if (document.fullscreenElement === rootEl.value) void document.exitFullscreen?.()
  if (currentCfi.value) void api.progress.save({ key: props.bookKey, cfi: currentCfi.value, percentage: percentage.value, chapter: currentChapter.value }).catch((): void => undefined)
})

defineExpose({ displayAuthor })
</script>

<style scoped>
.reader-root {
  --r-chrome-bg: var(--cal-panel, #ffffff);
  --r-chrome-text: var(--cal-ink, #1b1f24);
  --r-chrome-muted: var(--cal-ink-2, #66707c);
  --r-chrome-border: var(--cal-line, #e2e6ec);
  --r-chrome-hover: var(--cal-hover, #eef1f5);
  --r-accent: var(--cal-accent, #0b5fff);
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--reader-bg, #faf9f5);
  color: var(--r-chrome-text);
  font-family: 'Fira Sans', -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
}
.reader-bar { display: flex; align-items: center; gap: 6px; padding: 7px 10px; background: var(--r-chrome-bg); border-bottom: 1px solid var(--r-chrome-border); flex-shrink: 0; color: var(--r-chrome-text); }
.reader-heading { flex: 1; min-width: 0; display: flex; flex-direction: column; align-items: center; line-height: 1.25; text-align: center; }
.reader-heading strong { font-size: 14.5px; font-weight: 650; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.reader-heading span { font-size: 11px; color: var(--r-chrome-muted); max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.r-icon-btn { border: 0; background: transparent; color: var(--r-chrome-muted); width: 32px; height: 32px; border-radius: 8px; display: inline-grid; place-items: center; cursor: pointer; flex-shrink: 0; padding: 0; }
.r-icon-btn:hover:not(:disabled) { background: var(--r-chrome-hover); color: var(--r-chrome-text); }
.r-icon-btn:disabled { opacity: 0.4; cursor: default; }
.r-icon-btn.active { color: var(--r-accent); }
.r-icon-btn.small { width: 26px; height: 26px; border-radius: 6px; }
.reader-body { position: relative; flex: 1; min-height: 0; display: flex; }
.reader-stage { position: relative; flex: 1; min-width: 0; min-height: 0; overflow: hidden; background: var(--reader-bg, #faf9f5); }
.reader-overlay { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; background: color-mix(in srgb, var(--reader-bg, #faf9f5) 92%, transparent); color: var(--r-chrome-text); z-index: 5; font-size: 13px; }
.reader-error .r-btn { margin-top: 4px; }
.reader-foot { border-top: 1px solid var(--r-chrome-border); border-bottom: 0; padding: 7px 14px; gap: 10px; }
.reader-seek { flex: 1; accent-color: var(--r-accent); height: 4px; cursor: pointer; }
.reader-percent { font-size: 12px; font-variant-numeric: tabular-nums; min-width: 38px; text-align: right; }
.reader-foot-chapter { font-size: 12px; color: var(--r-chrome-muted); max-width: 42%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.r-btn { border: 1px solid var(--r-chrome-border); background: var(--r-chrome-bg); color: var(--r-chrome-text); border-radius: 8px; padding: 6px 11px; font-size: 12px; cursor: pointer; display: inline-flex; align-items: center; justify-content: center; gap: 5px; }
.r-btn:hover:not(:disabled) { background: var(--r-chrome-hover); }
.r-btn:disabled { opacity: 0.55; cursor: default; }
.r-chip { border: 1px solid var(--r-chrome-border); background: transparent; color: var(--r-chrome-text); border-radius: 999px; padding: 4px 10px; font-size: 12px; cursor: pointer; }
.r-chip.active { background: color-mix(in srgb, var(--r-accent) 16%, transparent); border-color: var(--r-accent); color: var(--r-accent); font-weight: 600; }
.r-select { width: 100%; border: 1px solid var(--r-chrome-border); background: var(--r-chrome-bg); color: var(--r-chrome-text); border-radius: 8px; padding: 6px 8px; font-size: 12px; }
.reader-panel-backdrop { position: absolute; inset: 0; z-index: 30; background: rgba(0, 0, 0, 0.3); display: flex; justify-content: flex-end; }
.reader-panel { width: min(370px, 92vw); height: 100%; background: var(--r-chrome-bg); color: var(--r-chrome-text); border-left: 1px solid var(--r-chrome-border); display: flex; flex-direction: column; box-shadow: -8px 0 30px rgba(0, 0, 0, 0.2); }
.panel-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 10px 12px; border-bottom: 1px solid var(--r-chrome-border); flex-shrink: 0; }
.panel-tabs { display: flex; gap: 2px; flex: 1; min-width: 0; }
.panel-tabs button { border: 0; background: transparent; color: var(--r-chrome-muted); padding: 6px 10px; border-radius: 7px; font-size: 12px; cursor: pointer; }
.panel-tabs button.active { background: var(--r-chrome-hover); color: var(--r-chrome-text); font-weight: 650; }
.panel-body { flex: 1; overflow-y: auto; padding: 10px; display: flex; flex-direction: column; gap: 2px; }
.panel-empty { color: var(--r-chrome-muted); font-size: 12px; padding: 8px 4px; line-height: 1.5; }
.panel-body h4 { margin: 12px 4px 4px; font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--r-chrome-muted); }
.toc-row { border: 0; background: transparent; color: var(--r-chrome-text); text-align: left; padding: 7px 8px; border-radius: 7px; font-size: 13px; cursor: pointer; line-height: 1.35; }
.toc-row:hover { background: var(--r-chrome-hover); }
.toc-row.active { background: color-mix(in srgb, var(--r-accent) 14%, transparent); color: var(--r-accent); font-weight: 600; }
.note-row { display: flex; align-items: flex-start; gap: 4px; padding: 4px 0; border-bottom: 1px solid var(--r-chrome-border); }
.note-row:last-child { border-bottom: 0; }
.note-main { flex: 1; min-width: 0; border: 0; background: transparent; color: inherit; text-align: left; cursor: pointer; display: flex; flex-direction: column; gap: 3px; padding: 6px 4px; border-radius: 6px; font-size: 12px; }
.note-main:hover { background: var(--r-chrome-hover); }
.note-main strong { font-size: 12px; font-weight: 600; }
.note-main span { color: var(--r-chrome-muted); font-size: 11px; }
.note-main em { color: var(--r-chrome-muted); font-size: 11px; font-style: normal; }
.annotation-row .anno-dot { width: 8px; height: 8px; border-radius: 50%; margin-top: 11px; flex-shrink: 0; }
.anno-quote { color: var(--r-chrome-text) !important; display: -webkit-box; -webkit-line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; line-height: 1.4; }
.search-form { display: flex; gap: 6px; margin-bottom: 8px; }
.search-form input { flex: 1; min-width: 0; border: 1px solid var(--r-chrome-border); background: var(--r-chrome-bg); color: var(--r-chrome-text); border-radius: 8px; padding: 6px 9px; font-size: 12px; outline: none; }
.search-form input:focus { border-color: var(--r-accent); }
.search-group { margin-bottom: 8px; }
.search-group-label { font-size: 11px; color: var(--r-chrome-muted); padding: 4px 4px 2px; font-weight: 600; }
.search-hit { display: block; width: 100%; border: 0; background: transparent; color: var(--r-chrome-text); text-align: left; padding: 6px 7px; border-radius: 7px; font-size: 12px; line-height: 1.45; cursor: pointer; }
.search-hit:hover { background: var(--r-chrome-hover); }
.search-hit mark { background: color-mix(in srgb, var(--r-accent) 28%, transparent); color: inherit; border-radius: 2px; }
.settings-body { gap: 12px; padding: 14px; }
.setting-block { display: flex; flex-direction: column; gap: 5px; font-size: 12px; }
.setting-label { color: var(--r-chrome-text); font-weight: 500; }
.setting-row { display: flex; gap: 6px; align-items: center; }
.setting-row.wrap { flex-wrap: wrap; }
.setting-block input[type="range"] { accent-color: var(--r-accent); width: 100%; }
.selection-popup { position: fixed; z-index: 60; display: flex; align-items: center; gap: 8px; padding: 6px 8px; border-radius: 10px; background: var(--cal-panel, #ffffff); color: var(--cal-ink, #1b1f24); border: 1px solid var(--cal-line, #e2e6ec); box-shadow: 0 8px 24px rgba(0, 0, 0, 0.25); }
.selection-colors { display: flex; gap: 5px; }
.color-swatch { width: 20px; height: 20px; border-radius: 50%; border: 1px solid rgba(0, 0, 0, 0.18); cursor: pointer; padding: 0; }
.color-swatch:hover { transform: scale(1.1); }
.selection-action { border: 0; background: transparent; color: inherit; display: inline-flex; align-items: center; gap: 4px; font-size: 12px; cursor: pointer; padding: 3px 5px; border-radius: 6px; }
.selection-action:hover { background: var(--cal-hover, #eef1f5); }
.spin { animation: spin 1s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
@media (max-width: 640px) {
  .reader-foot-chapter { display: none; }
  .reader-heading { align-items: flex-start; text-align: left; }
}

.reader-root, .reader-root * { scrollbar-width: none; -ms-overflow-style: none; }
.reader-root *::-webkit-scrollbar { width: 0; height: 0; display: none; }
</style>
