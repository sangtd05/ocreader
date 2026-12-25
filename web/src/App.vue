<template>
  <div class="books-app" :class="{ dragging: dragActive }" @dragenter.prevent="onDragEnter" @dragover.prevent="dragActive = true" @dragleave.prevent="onDragLeave" @drop.prevent="onDrop">
    <div class="lib-body">
      <aside class="lib-sidebar" :class="{ open: sidebarOpen, resizing: resizingSidebar }" :style="{ '--side-w': `${sidebarWidth}px` }" aria-label="Library navigation">
        <div class="side-brand">
          <div class="brand-text"><strong>Books</strong><span>Library</span></div>
        </div>
        <div class="side-scroll">
          <div class="side-caption">Library</div>
          <nav class="side-nav">
            <button class="side-row" :class="{ active: shelfFilter === 'reading' }" @click="chooseShelf('reading')"><BookOpen :size="17" /><span class="side-label">Reading</span><span class="side-count">{{ counts.reading }}</span></button>
            <button class="side-row" :class="{ active: shelfFilter === 'all' }" @click="chooseShelf('all')"><LayoutGrid :size="17" /><span class="side-label">All books</span><span class="side-count">{{ counts.all }}</span></button>
            <button class="side-row" :class="{ active: shelfFilter === 'finished' }" @click="chooseShelf('finished')"><CheckCheck :size="17" /><span class="side-label">Finished</span><span class="side-count">{{ counts.finished }}</span></button>
          </nav>
          <template v-if="facetGroups.length">
            <div class="side-caption">Filter</div>
            <section v-for="group in facetGroups" :key="group.key" class="side-group">
              <button class="group-head" :aria-expanded="openGroups[group.key]" @click="openGroups[group.key] = !openGroups[group.key]">
                <component :is="group.icon" :size="16" />
                <span>{{ group.label }}</span>
                <span class="group-count">{{ group.entries.length }}</span>
                <ChevronDown :size="15" class="group-chevron" :class="{ closed: !openGroups[group.key] }" />
              </button>
              <div v-show="openGroups[group.key]" class="group-items">
                <button
                  v-for="entry in group.entries"
                  :key="entry.name"
                  class="side-row sub"
                  :class="{ active: filters[group.key] === entry.name }"
                  :title="entry.name"
                  @click="toggleFacet(group.key, entry.name)"
                >
                  <span class="facet-dot" />
                  <span class="side-label">{{ entry.name }}</span>
                  <span class="side-count">{{ entry.count }}</span>
                </button>
              </div>
            </section>
          </template>
        </div>
        <div class="side-footer">
          <button class="btn primary wide" :disabled="uploading" @click="pickFiles"><Upload :size="16" /> Upload EPUB</button>
          <button class="btn wide" :disabled="loading || !!openingKey" @click="scanLibrary"><RefreshCw :size="16" :class="{ spin: loading }" /> Scan library</button>
        </div>
        <div class="side-resizer" role="separator" aria-orientation="vertical" title="Drag to resize · double click to reset" @pointerdown="startResize" @dblclick="resetSidebarWidth" />
      </aside>
      <div v-if="sidebarOpen" class="side-backdrop" @click="sidebarOpen = false" />

      <main class="lib-main">
        <div class="lib-toolbar">
          <button class="sidebar-toggle" title="Library navigation" aria-label="Library navigation" @click="sidebarOpen = !sidebarOpen"><PanelLeft :size="20" /></button>
          <div class="toolbar-right">
            <div class="lib-search">
              <Search :size="16" />
              <input v-model="query" type="search" placeholder="Search title, author, series, tags…" aria-label="Search library">
            </div>
            <select v-model="sortMode" class="lib-select" aria-label="Sort books">
              <option value="recent">Recently read</option>
              <option value="added">Recently added</option>
              <option value="title">Title A–Z</option>
              <option value="author">Author A–Z</option>
              <option value="series">Series A–Z</option>
              <option value="rating">Rating</option>
            </select>
            <div class="view-toggle" role="group" aria-label="Library view">
              <button :class="{ active: viewMode === 'grid' }" title="Grid view" @click="viewMode = 'grid'"><LayoutGrid :size="17" /></button>
              <button :class="{ active: viewMode === 'list' }" title="List view" @click="viewMode = 'list'"><List :size="17" /></button>
            </div>
            <button v-if="hasActiveFacet" class="link-btn" @click="clearFacets">Clear filters</button>
          </div>
        </div>

        <div v-if="error" class="lib-error">
          <span>{{ error }}</span>
          <button title="Dismiss" @click="error = ''"><X :size="16" /></button>
        </div>

        <div v-if="uploading || indexingCount > 0" class="lib-status">
          <Loader2 :size="16" class="spin" />
          <span v-if="uploading">Uploading {{ uploadName }}…</span>
          <span v-else>Extracting metadata and covers… {{ indexingCount }} left</span>
        </div>

        <div class="lib-scroll">
      <section v-if="shelfFilter === 'reading' && !query && !hasActiveFacet && continueBooks.length" class="continue-block">
        <h2>Continue reading</h2>
        <div class="continue-row">
          <button v-for="book in continueBooks" :key="'continue-' + book.id" class="continue-card" @click="openDetails(book)">
            <div class="continue-cover">
              <img v-if="coverUrls[book.id]" :src="coverUrls[book.id]" alt="" loading="lazy">
              <span v-else>{{ initials(book) }}</span>
            </div>
            <div class="continue-info">
              <strong :title="displayTitle(book)">{{ displayTitle(book) }}</strong>
              <span>{{ Math.round(book.progress * 100) }}%<template v-if="book.chapter"> · {{ book.chapter }}</template></span>
              <div class="continue-bar"><div :style="{ width: `${Math.round(book.progress * 100)}%` }" /></div>
            </div>
          </button>
        </div>
      </section>

      <div v-if="loading" class="lib-state">
        <Loader2 :size="26" class="spin" />
        <span>Loading library…</span>
      </div>
      <div v-else-if="!filteredBooks.length" class="lib-state">
        <div class="state-icon"><BookOpen :size="34" /></div>
        <strong>{{ emptyTitle }}</strong>
        <span>{{ emptyDescription }}</span>
        <button v-if="shelfFilter === 'all' && !query && !hasActiveFacet" class="btn primary" @click="pickFiles"><Upload :size="16" /> Upload your first EPUB</button>
        <button v-else-if="hasActiveFacet || query" class="btn" @click="clearAllFilters">Clear filters</button>
      </div>

      <div v-else-if="viewMode === 'grid'" class="book-grid">
        <h2 v-if="shelfFilter === 'reading' && !query && !hasActiveFacet && continueBooks.length" class="grid-heading">All books</h2>
        <article
          v-for="book in pagedBooks"
          :key="book.id"
          class="book-card"
          role="button"
          tabindex="0"
          @click="openDetails(book)"
          @keydown.enter.prevent="openDetails(book)"
        >
          <div class="book-cover" :style="{ background: placeholderStyle(book) }">
            <img v-if="coverUrls[book.id]" :src="coverUrls[book.id]" alt="" loading="lazy">
            <span v-else class="cover-initials">{{ initials(book) }}</span>
            <span v-if="isFinished(book)" class="cover-badge finished">Finished</span>
            <span v-else-if="book.progress > 0" class="cover-badge">{{ Math.round(book.progress * 100) }}%</span>
            <div v-if="book.progress > 0" class="cover-progress"><div :style="{ width: `${Math.round(book.progress * 100)}%` }" /></div>
          </div>
          <strong class="book-title" :title="displayTitle(book)">{{ displayTitle(book) }}</strong>
          <span class="book-author" :title="displayAuthor(book)">{{ displayAuthor(book) }}</span>
          <span v-if="book.series" class="book-series" :title="seriesLabel(book)">{{ seriesLabel(book) }}</span>
          <div v-if="book.tags.length || book.rating" class="book-meta-row">
            <span v-if="book.rating" class="mini-rating" :title="`${book.rating} / 5`">
              <Star :size="11" fill="currentColor" /> {{ book.rating }}
            </span>
            <button v-for="tag in book.tags.slice(0, 2)" :key="tag" class="tag-chip" :title="`Filter by ${tag}`" @click.stop="filterByTag(tag)">{{ tag }}</button>
            <span v-if="book.tags.length > 2" class="more-tags">+{{ book.tags.length - 2 }}</span>
          </div>
        </article>
      </div>

      <div v-else class="book-list">
        <h2 v-if="shelfFilter === 'reading' && !query && !hasActiveFacet && continueBooks.length" class="grid-heading">All books</h2>
        <article
          v-for="book in pagedBooks"
          :key="book.id"
          class="book-row"
          role="button"
          tabindex="0"
          @click="openDetails(book)"
          @keydown.enter.prevent="openDetails(book)"
        >
          <div class="row-cover" :style="{ background: placeholderStyle(book) }">
            <img v-if="coverUrls[book.id]" :src="coverUrls[book.id]" alt="" loading="lazy">
            <span v-else>{{ initials(book) }}</span>
          </div>
          <div class="row-main">
            <strong :title="displayTitle(book)">{{ displayTitle(book) }}</strong>
            <span class="row-author">{{ displayAuthor(book) }}<template v-if="book.series"> · {{ seriesLabel(book) }}</template></span>
            <div v-if="book.tags.length" class="row-tags">
              <button v-for="tag in book.tags.slice(0, 4)" :key="tag" class="tag-chip" @click.stop="filterByTag(tag)">{{ tag }}</button>
              <span v-if="book.tags.length > 4" class="more-tags">+{{ book.tags.length - 4 }}</span>
            </div>
          </div>
          <div class="row-side">
            <span v-if="book.rating" class="mini-rating"><Star :size="11" fill="currentColor" /> {{ book.rating }}</span>
            <span class="row-status" :class="isFinished(book) ? 'finished' : book.progress > 0 ? 'reading' : 'unread'">{{ statusLabel(book) }}</span>
            <div v-if="book.progress > 0" class="row-progress"><div :style="{ width: `${Math.round(book.progress * 100)}%` }" /></div>
          </div>
        </article>
      </div>

      <footer v-if="totalPages > 1" class="pager">
        <button class="btn ghost" :disabled="page <= 1" @click="page--"><ChevronLeft :size="16" /> Previous</button>
        <span>{{ page }} / {{ totalPages }} · {{ filteredBooks.length }} books</span>
        <button class="btn ghost" :disabled="page >= totalPages" @click="page++">Next <ChevronRight :size="16" /></button>
      </footer>
    </div>

      </main>
    </div>

    <BookDetails
      v-if="detailBook"
      :book="detailBook"
      :cover-url="coverUrls[detailBook.id]"
      :api="api"
      @close="detailKey = ''"
      @updated="onBookUpdated"
      @read="readFromDetails"
      @remove="removeBook"
    />

    <input ref="fileInputEl" class="hidden-input" type="file" accept=".epub,application/epub+zip" multiple @change="onFilesPicked">

    <div v-if="dragActive" class="drop-overlay">
      <Upload :size="42" />
      <strong>Drop EPUB files to add to your library</strong>
      <span>Only .epub files are supported</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { BookOpen, CheckCheck, ChevronDown, ChevronLeft, ChevronRight, Globe, LayoutGrid, Library, List, Loader2, PanelLeft, RefreshCw, Search, Star, Tag, Upload, User, X } from 'lucide-vue-next'
import { useClientService, useMessages, useSpacesStore } from '@opencloud-eu/web-pkg'
import type { SpaceResource } from '@opencloud-eu/web-client'
import BookDetails from './BookDetails.vue'
import { apiError } from './apiCore'
import { useReaderApi } from './api'
import { bookKey, deleteEpubFile, ensureBooksFolder, getPersonalSpace, pathForKey, readEpubBytes, scanEpubFiles, uploadEpubFile } from './files'
import { extractEpubMetadata, patchFromExtracted } from './epub'
import { saveHandoff } from './handoff'
import type { Book, EpubFileInfo, ExtractedEpub, MetaPatch } from './types'

const READER_PAGE = '/assets/apps/books/reader/index.html'

const api = useReaderApi()
const clientService = useClientService()
const spacesStore = useSpacesStore()
const messages = useMessages()

const space = ref<SpaceResource | null>(null)
const books = ref<Book[]>([])
const coverUrls = ref<Record<number, string>>({})
const loading = ref(true)
const error = ref('')
const uploadName = ref('')
const uploading = ref(false)
const indexingCount = ref(0)
const openingKey = ref('')
const detailKey = ref('')
const sidebarOpen = ref(false)
const openGroups = reactive<Record<FacetKey, boolean>>({ author: false, series: false, tag: false, language: false })
const sidebarWidth = ref(readSidebarWidth())
const resizingSidebar = ref(false)
let resizeStartX = 0
let resizeStartWidth = 0
const fileInputEl = ref<HTMLInputElement | null>(null)
const shelfFilter = ref<'reading' | 'all' | 'finished'>('reading')
const query = ref('')
const sortMode = ref<'recent' | 'added' | 'title' | 'author' | 'series' | 'rating'>('recent')
const viewMode = ref<'grid' | 'list'>('grid')
const filters = reactive({ author: '', series: '', tag: '', language: '' })
const page = ref(1)
const perPage = 24
const INITIAL_SCAN_KEY = 'books.initialScanDone'
const LAST_SCAN_KEY = 'books.lastScanAt'
const SCAN_INTERVAL_MS = 24 * 60 * 60 * 1000
let scanRunning = false
const dragActive = ref(false)
let dragDepth = 0
let extracting = false
let focusTimer: number | undefined
let dailyTimer: number | undefined
let lastFocusReload = 0
let channel: BroadcastChannel | null = null

const detailBook = computed(() => books.value.find((b) => b.key === detailKey.value) || null)

type FacetKey = 'author' | 'series' | 'tag' | 'language'

function facetEntries(list: Book[], valuesOf: (book: Book) => string[]): Array<{ name: string, count: number }> {
  const counts = new Map<string, { name: string, count: number }>()
  for (const book of list) {
    const seen = new Set<string>()
    for (const raw of valuesOf(book) || []) {
      const value = String(raw || '').trim()
      if (!value) continue
      const key = value.toLowerCase()
      if (seen.has(key)) continue
      seen.add(key)
      const entry = counts.get(key) || { name: value, count: 0 }
      entry.count++
      counts.set(key, entry)
    }
  }
  return [...counts.values()].sort((a, b) => b.count - a.count || a.name.localeCompare(b.name))
}

const facetGroups = computed(() => {
  const q = query.value.trim().toLowerCase()
  const base = books.value.filter((book) => {
    if (shelfFilter.value === 'reading' && isFinished(book)) return false
    if (shelfFilter.value === 'finished' && !isFinished(book)) return false
    if (!q) return true
    const haystack = `${displayTitle(book)} ${displayAuthor(book)} ${book.filename} ${book.series} ${(book.tags || []).join(' ')} ${book.publisher} ${book.isbn} ${book.description}`.toLowerCase()
    return haystack.includes(q)
  })
  return [
    { key: 'author' as FacetKey, label: 'Authors', icon: User, entries: facetEntries(base, (b) => b.authors?.length ? b.authors : [b.author]) },
    { key: 'series' as FacetKey, label: 'Series', icon: Library, entries: facetEntries(base, (b) => b.series ? [b.series] : []) },
    { key: 'tag' as FacetKey, label: 'Tags', icon: Tag, entries: facetEntries(base, (b) => b.tags || []) },
    { key: 'language' as FacetKey, label: 'Languages', icon: Globe, entries: facetEntries(base, (b) => b.language ? [b.language] : []) }
  ].filter((group) => group.entries.length)
})

const hasActiveFacet = computed(() => !!(filters.author || filters.series || filters.tag || filters.language))

const counts = computed(() => {
  const finished = books.value.filter(isFinished).length
  return { all: books.value.length, finished, reading: books.value.length - finished }
})

const filteredBooks = computed(() => {
  const q = query.value.trim().toLowerCase()
  const list = books.value.filter((book) => {
    if (shelfFilter.value === 'reading' && isFinished(book)) return false
    if (shelfFilter.value === 'finished' && !isFinished(book)) return false
    if (filters.author && !(book.authors?.length ? book.authors : [book.author]).includes(filters.author)) return false
    if (filters.series && book.series !== filters.series) return false
    if (filters.tag && !(book.tags || []).some((t) => t.toLowerCase() === filters.tag.toLowerCase())) return false
    if (filters.language && book.language !== filters.language) return false
    if (!q) return true
    const haystack = `${displayTitle(book)} ${displayAuthor(book)} ${book.filename} ${book.series} ${(book.tags || []).join(' ')} ${book.publisher} ${book.isbn} ${book.description}`.toLowerCase()
    return haystack.includes(q)
  })
  const sorted = [...list]
  if (sortMode.value === 'title') sorted.sort((a, b) => displayTitle(a).localeCompare(displayTitle(b)))
  else if (sortMode.value === 'author') sorted.sort((a, b) => displayAuthor(a).localeCompare(displayAuthor(b)) || displayTitle(a).localeCompare(displayTitle(b)))
  else if (sortMode.value === 'series') sorted.sort((a, b) => (a.series || '\uffff').localeCompare(b.series || '\uffff') || (a.series_index || 0) - (b.series_index || 0) || displayTitle(a).localeCompare(displayTitle(b)))
  else if (sortMode.value === 'rating') sorted.sort((a, b) => (b.rating || 0) - (a.rating || 0) || displayTitle(a).localeCompare(displayTitle(b)))
  else if (sortMode.value === 'added') sorted.sort((a, b) => b.mtime - a.mtime || b.id - a.id)
  else sorted.sort((a, b) => b.updated_at - a.updated_at || b.id - a.id)
  return sorted
})

const totalPages = computed(() => Math.max(1, Math.ceil(filteredBooks.value.length / perPage)))
const pagedBooks = computed(() => {
  const p = Math.min(page.value, totalPages.value)
  return filteredBooks.value.slice((p - 1) * perPage, p * perPage)
})

const continueBooks = computed(() => books.value
  .filter((b) => !isFinished(b) && b.progress > 0.001)
  .sort((a, b) => b.updated_at - a.updated_at)
  .slice(0, 10))

const emptyTitle = computed(() => {
  if (query.value.trim() || hasActiveFacet.value) return 'No matching books'
  if (shelfFilter.value === 'finished') return 'No finished books yet'
  if (shelfFilter.value === 'reading') return 'Your reading shelf is empty'
  return 'Your library is empty'
})
const emptyDescription = computed(() => {
  if (query.value.trim() || hasActiveFacet.value) return 'Try a different search or clear the filters.'
  if (shelfFilter.value === 'finished') return 'Books appear here when you reach the end.'
  if (shelfFilter.value === 'reading') return 'Upload an EPUB or add one to the /Books folder in OpenCloud Files.'
  return 'Upload an EPUB file or put EPUBs in your /Books folder in OpenCloud Files.'
})

watch([shelfFilter, query, sortMode, () => filters.author, () => filters.series, () => filters.tag, () => filters.language], () => { page.value = 1 })
watch(totalPages, (max) => { if (page.value > max) page.value = max })

function isFinished(book: Book): boolean {
  return book.progress >= 0.995
}

function statusLabel(book: Book): string {
  if (isFinished(book)) return 'Finished'
  if (book.progress > 0) return `Reading ${Math.round(book.progress * 100)}%`
  return 'Unread'
}

function displayTitle(book: Book): string {
  return book.title?.trim() || book.filename.replace(/\.epub$/i, '') || 'Untitled book'
}

function displayAuthor(book: Book): string {
  if (book.authors?.length) return book.authors.join(', ')
  return book.author?.trim() || 'Unknown author'
}

function seriesLabel(book: Book): string {
  if (!book.series) return ''
  return book.series_index ? `${book.series} #${book.series_index}` : book.series
}

function initials(book: Book): string {
  const words = displayTitle(book).split(/\s+/).filter(Boolean)
  return (words.slice(0, 2).map((w) => w[0]?.toUpperCase()).join('') || 'EP').slice(0, 2)
}

function placeholderStyle(book: Book): string {
  let hash = 0
  const text = displayTitle(book)
  for (let i = 0; i < text.length; i++) hash = (hash * 31 + text.charCodeAt(i)) >>> 0
  const hue = hash % 360
  return `background: linear-gradient(145deg, hsl(${hue} 34% 30%), hsl(${(hue + 35) % 360} 30% 20%));`
}

function readSidebarWidth(): number {
  try {
    const saved = Number(window.localStorage.getItem('ocbooks.sidebarWidth'))
    if (Number.isFinite(saved) && saved >= 200 && saved <= 460) return saved
  } catch {
    // storage unavailable
  }
  return 262
}

function saveSidebarWidth() {
  try {
    window.localStorage.setItem('ocbooks.sidebarWidth', String(Math.round(sidebarWidth.value)))
  } catch {
    // storage unavailable
  }
}

function onResizeMove(e: PointerEvent) {
  if (!resizingSidebar.value) return
  sidebarWidth.value = Math.min(460, Math.max(200, resizeStartWidth + e.clientX - resizeStartX))
}

function stopResize() {
  if (!resizingSidebar.value) return
  resizingSidebar.value = false
  window.removeEventListener('pointermove', onResizeMove)
  window.removeEventListener('pointerup', stopResize)
  window.removeEventListener('pointercancel', stopResize)
  document.body.style.userSelect = ''
  saveSidebarWidth()
}

function startResize(e: PointerEvent) {
  if (e.button !== 0) return
  resizingSidebar.value = true
  resizeStartX = e.clientX
  resizeStartWidth = sidebarWidth.value
  window.addEventListener('pointermove', onResizeMove)
  window.addEventListener('pointerup', stopResize)
  window.addEventListener('pointercancel', stopResize)
  document.body.style.userSelect = 'none'
  e.preventDefault()
}

function resetSidebarWidth() {
  sidebarWidth.value = 262
  saveSidebarWidth()
}

function setFilter(next: 'reading' | 'all' | 'finished') {
  shelfFilter.value = next
  page.value = 1
}

function chooseShelf(next: 'reading' | 'all' | 'finished') {
  setFilter(next)
  sidebarOpen.value = false
}

function toggleFacet(key: FacetKey, name: string) {
  filters[key] = filters[key] === name ? '' : name
  page.value = 1
  sidebarOpen.value = false
}

function clearFacets() {
  filters.author = ''
  filters.series = ''
  filters.tag = ''
  filters.language = ''
}

function clearAllFilters() {
  query.value = ''
  clearFacets()
}

function filterByTag(tag: string) {
  filters.tag = tag
  shelfFilter.value = 'all'
  page.value = 1
  sidebarOpen.value = false
}

function pickFiles() {
  fileInputEl.value?.click()
}

function onFilesPicked(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ''
  if (files.length) void uploadFiles(files)
}

function onDragEnter(event: DragEvent) {
  if (!event.dataTransfer?.types?.includes('Files')) return
  dragDepth++
  dragActive.value = true
}

function onDragLeave() {
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) dragActive.value = false
}

function onDrop(event: DragEvent) {
  dragDepth = 0
  dragActive.value = false
  const files = Array.from(event.dataTransfer?.files || [])
  if (files.length) void uploadFiles(files)
}

async function loadCover(book: Book) {
  if (!book.has_cover || coverUrls.value[book.id]) return
  try {
    const blob = await api.books.cover(book.id)
    if (coverUrls.value[book.id]) URL.revokeObjectURL(coverUrls.value[book.id])
    coverUrls.value = { ...coverUrls.value, [book.id]: URL.createObjectURL(blob) }
  } catch {
    // cover can be missing after a rescan
  }
}

function adoptBooks(next: Book[]) {
  const previous = new Map(books.value.map((b) => [b.key, b]))
  books.value = next
  for (const book of books.value) {
    const old = previous.get(book.key)
    if (old && old.title && !book.title) book.title = old.title
    void loadCover(book)
  }
  const keys = new Set(books.value.map((b) => b.id))
  for (const [id, url] of Object.entries(coverUrls.value)) {
    if (!keys.has(Number(id))) {
      URL.revokeObjectURL(url)
      const nextMap = { ...coverUrls.value }
      delete nextMap[Number(id)]
      coverUrls.value = nextMap
    }
  }
}

async function syncLibrary(): Promise<EpubFileInfo[]> {
  if (!space.value) return []
  await ensureBooksFolder(space.value, clientService)
  const files = await scanEpubFiles(space.value, clientService)
  const inputs = files.map((f) => ({ key: f.key, filename: f.name, size: f.size, mtime: f.mtime }))
  const res = await api.books.sync(inputs)
  adoptBooks(res.books)
  return files
}

async function extractMissing(files: EpubFileInfo[]) {
  if (extracting || !space.value) return
  extracting = true
  try {
    const byKey = new Map(files.map((f) => [f.key, f]))
    const queue = books.value.filter((b) => !b.extracted && byKey.has(b.key))
    indexingCount.value = queue.length
    for (const book of queue) {
      if (!space.value || !books.value.some((b) => b.key === book.key)) {
        indexingCount.value = Math.max(0, indexingCount.value - 1)
        continue
      }
      try {
        const info = byKey.get(book.key)
        const path = info?.path || pathForKey(book.key)
        const bytes = await readEpubBytes(space.value, path, clientService)
        const file = new File([bytes], book.filename || info?.name || 'book.epub', { type: 'application/epub+zip' })
        let meta: ExtractedEpub
        try {
          meta = await extractEpubMetadata(file)
        } catch {
          meta = {}
        }
        const patch = patchFromExtracted(meta) as MetaPatch
        if (!patch.title) patch.title = book.title || book.filename.replace(/\.epub$/i, '') || 'Untitled book'
        if (!patch.authors?.length && !book.authors?.length && book.author) patch.authors = [book.author]
        const res = await api.books.meta(book.key, patch)
        onBookUpdated(res.book)
      } catch {
        // one corrupt or unreadable file should not block the rest of the library
      } finally {
        indexingCount.value = Math.max(0, indexingCount.value - 1)
      }
    }
  } finally {
    extracting = false
    indexingCount.value = 0
  }
}

function markScanDone(): void {
  try {
    localStorage.setItem(INITIAL_SCAN_KEY, '1')
    localStorage.setItem(LAST_SCAN_KEY, String(Date.now()))
  } catch {
  }
}

function initialScanDone(): boolean {
  try {
    return localStorage.getItem(INITIAL_SCAN_KEY) === '1'
  } catch {
    return true
  }
}

function dailyScanDue(): boolean {
  try {
    const raw = localStorage.getItem(LAST_SCAN_KEY)
    if (!raw) {
      localStorage.setItem(LAST_SCAN_KEY, String(Date.now()))
      return false
    }
    const last = Number(raw)
    return Number.isFinite(last) && Date.now() - last >= SCAN_INTERVAL_MS
  } catch {
    return false
  }
}

async function runDailyScan(): Promise<void> {
  if (scanRunning || !space.value) return
  scanRunning = true
  try {
    const files = await syncLibrary()
    markScanDone()
    await extractMissing(files)
  } catch {
  } finally {
    scanRunning = false
  }
}

async function scanLibrary() {
  if (!space.value) return
  loading.value = true
  error.value = ''
  try {
    const files = await syncLibrary()
    markScanDone()
    loading.value = false
    void extractMissing(files)
  } catch (e) {
    loading.value = false
    error.value = apiError(e)
  }
}

async function reloadBooks() {
  if (!space.value || uploading.value || openingKey.value) return
  try {
    const res = await api.books.list()
    adoptBooks(res.books)
  } catch {
    // silent background refresh
  }
}

async function uploadFiles(inputFiles: File[]) {
  const epubs = inputFiles.filter((f) => f.name.toLowerCase().endsWith('.epub'))
  if (!epubs.length) {
    error.value = 'Only EPUB files are supported.'
    return
  }
  if (!space.value) return
  uploading.value = true
  error.value = ''
  try {
    for (const file of epubs) {
      uploadName.value = file.name
      const bytes = await file.arrayBuffer()
      let meta: ExtractedEpub = {}
      try {
        meta = await extractEpubMetadata(new File([bytes], file.name, { type: 'application/epub+zip' }))
      } catch {
        meta = {}
      }
      const path = await uploadEpubFile(space.value, file.name, bytes, clientService)
      const key = bookKey(space.value, path)
      const name = path.split('/').pop() || file.name
      const res = await api.books.sync([{ key, filename: name, size: bytes.byteLength, mtime: Math.floor(Date.now() / 1000) }])
      adoptBooks(res.books)
      const patch = patchFromExtracted(meta) as MetaPatch
      if (!patch.title) patch.title = file.name.replace(/\.epub$/i, '')
      try {
        const metaRes = await api.books.meta(key, patch)
        onBookUpdated(metaRes.book)
      } catch {
        // metadata will be extracted by the next scan
      }
    }
    showMessage('Upload complete')
  } catch (e) {
    error.value = apiError(e)
  } finally {
    uploading.value = false
    uploadName.value = ''
  }
}

function showMessage(text: string) {
  messages.showMessage({ title: text, timeout: 2500 })
}

function openBlankTab(title: string): Window | null {
  const win = window.open('about:blank', '_blank')
  if (!win) return null
  try {
    win.document.title = `Opening ${title}…`
    win.document.body.style.cssText = 'margin:0;height:100vh;display:flex;align-items:center;justify-content:center;font:15px system-ui,sans-serif;background:#1f1e1d;color:#d1cfc5;'
    win.document.body.textContent = `Opening ${title}…`
  } catch {
    // about:blank inaccessible on some browsers; navigation below still works
  }
  return win
}

async function openBook(book: Book) {
  if (!space.value || openingKey.value) return
  openingKey.value = book.key
  error.value = ''
  const win = openBlankTab(displayTitle(book))
  if (!win) {
    openingKey.value = ''
    error.value = 'The reader opens in a new tab. Allow pop-ups for this site and try again.'
    return
  }
  try {
    const path = pathForKey(book.key)
    const bytes = await readEpubBytes(space.value, path, clientService)
    const { ticket } = await api.readerTicket.create()
    const filename = book.filename || path.split('/').pop() || 'book.epub'
    await saveHandoff({
      ticket,
      bookKey: book.key,
      filename,
      title: displayTitle(book),
      author: book.author || '',
      bytes,
      createdAt: Date.now()
    })
    win.location.replace(`${READER_PAGE}?ticket=${encodeURIComponent(ticket)}`)
  } catch (e) {
    try { win.close() } catch { /* ignore */ }
    error.value = apiError(e)
  } finally {
    openingKey.value = ''
  }
}

function openDetails(book: Book) {
  detailKey.value = book.key
}

function onBookUpdated(book: Book) {
  const idx = books.value.findIndex((b) => b.key === book.key)
  if (idx >= 0) {
    books.value[idx] = { ...books.value[idx], ...book }
    books.value = [...books.value]
    void loadCover(books.value[idx])
  }
}

function readFromDetails(book: Book) {
  detailKey.value = ''
  void openBook(book)
}

async function removeBook(book: Book) {
  if (!space.value) return
  if (!window.confirm(`Remove “${displayTitle(book)}” from OpenCloud Files and the library?`)) return
  try {
    await deleteEpubFile(space.value, pathForKey(book.key), clientService)
    await api.books.remove(book.key)
    const url = coverUrls.value[book.id]
    if (url) URL.revokeObjectURL(url)
    books.value = books.value.filter((b) => b.key !== book.key)
    if (detailKey.value === book.key) detailKey.value = ''
  } catch (e) {
    error.value = apiError(e)
  }
}

function onChannelMessage(event: MessageEvent) {
  const data = event.data as { key?: string; percentage?: number; chapter?: string; cfi?: string; updated_at?: number; type?: string } | null
  if (!data?.key) return
  const idx = books.value.findIndex((b) => b.key === data.key)
  if (idx < 0) return
  const book = books.value[idx]
  if (typeof data.percentage === 'number') book.progress = data.percentage
  if (typeof data.chapter === 'string') book.chapter = data.chapter
  if (typeof data.cfi === 'string') book.cfi = data.cfi
  if (typeof data.updated_at === 'number') book.updated_at = data.updated_at
  books.value = [...books.value]
}

function onVisibilityChange() {
  if (document.visibilityState === 'visible') onWindowFocus()
}

function onWindowFocus() {
  const now = Date.now()
  if (now - lastFocusReload < 1500) return
  lastFocusReload = now
  if (focusTimer) window.clearTimeout(focusTimer)
  focusTimer = window.setTimeout(() => {
    void reloadBooks()
  }, 250)
}

onMounted(async () => {
  window.addEventListener('focus', onWindowFocus)
  document.addEventListener('visibilitychange', onVisibilityChange)
  channel = new BroadcastChannel('ocbooks')
  channel.onmessage = onChannelMessage
  loading.value = true
  try {
    space.value = await getPersonalSpace(clientService, spacesStore)
    try {
      const res = await api.books.list()
      adoptBooks(res.books)
    } catch {
    }
    loading.value = false
    if (!books.value.length && !initialScanDone()) {
      await scanLibrary()
      return
    }
    if (dailyScanDue()) void runDailyScan()
    else dailyTimer = window.setInterval(() => {
      if (dailyScanDue()) void runDailyScan()
    }, 60_000)
  } catch (e) {
    loading.value = false
    error.value = apiError(e)
  }
})

onBeforeUnmount(() => {
  stopResize()
  window.removeEventListener('focus', onWindowFocus)
  document.removeEventListener('visibilitychange', onVisibilityChange)
  channel?.close()
  channel = null
  if (focusTimer) window.clearTimeout(focusTimer)
  if (dailyTimer) window.clearInterval(dailyTimer)
  for (const url of Object.values(coverUrls.value)) URL.revokeObjectURL(url)
})
</script>

<style scoped>
.books-app {
  background: var(--cal-bg);
  color: var(--cal-ink);
  font-family: var(--cal-font-sans);
  font-size: 14px;
  position: relative;
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.books-app button, .books-app input, .books-app select { font: inherit; color: inherit; }
.books-app button { cursor: pointer; }
.books-app button:disabled { opacity: 0.55; cursor: default; }
.hidden-input { display: none; }
.lib-head { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 20px 26px 12px; flex-shrink: 0; }
.lib-heading h1 { margin: 0; font-size: 24px; font-weight: 700; letter-spacing: -0.02em; color: var(--cal-ink); }
.lib-heading p { margin: 4px 0 0; font-size: 12px; color: var(--cal-ink-2); }
.lib-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.btn { border: 1px solid var(--cal-line); background: var(--cal-panel); color: var(--cal-ink); border-radius: 9px; padding: 7px 12px; font-size: 13px; font-weight: 500; display: inline-flex; align-items: center; gap: 6px; }
.btn:hover:not(:disabled) { background: var(--cal-hover); }
.btn.primary { background: var(--cal-accent); border-color: transparent; color: var(--cal-accent-contrast); font-weight: 650; }
.btn.primary:hover:not(:disabled) { background: var(--cal-accent-hover); }
.btn.ghost { background: transparent; }
.lib-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 4px 26px 12px; border-bottom: 1px solid var(--cal-line); flex-shrink: 0; flex-wrap: wrap; }
.tabs { display: inline-flex; border: 1px solid var(--cal-line); border-radius: 10px; padding: 3px; gap: 2px; background: var(--cal-side); }
.tabs button { border: 0; background: transparent; color: var(--cal-ink-2); padding: 5px 12px; border-radius: 7px; font-size: 12px; display: inline-flex; align-items: center; gap: 6px; }
.tabs button span { font-size: 11px; opacity: 0.75; font-variant-numeric: tabular-nums; }
.tabs button.active { background: var(--cal-panel); color: var(--cal-ink); font-weight: 650; box-shadow: 0 1px 3px rgba(0, 0, 0, 0.14); }
.toolbar-right { display: flex; align-items: center; gap: 8px; flex: 1; justify-content: flex-end; min-width: 300px; }
.lib-search { position: relative; flex: 1; max-width: 360px; min-width: 140px; }
.lib-search svg { position: absolute; left: 10px; top: 50%; transform: translateY(-50%); color: var(--cal-ink-3); pointer-events: none; }
.lib-search input { width: 100%; box-sizing: border-box; border: 1px solid var(--cal-line); background: var(--cal-input); color: var(--cal-ink); border-radius: 9px; padding: 7px 10px 7px 31px; font-size: 13px; outline: none; }
.lib-search input:focus { border-color: var(--cal-accent); }
.lib-select { border: 1px solid var(--cal-line); background: var(--cal-input); color: var(--cal-ink); border-radius: 9px; padding: 7px 9px; font-size: 12px; outline: none; }
.lib-select.small { padding: 5px 8px; font-size: 12px; }
.view-toggle { display: inline-flex; border: 1px solid var(--cal-line); border-radius: 9px; overflow: hidden; background: var(--cal-panel); }
.view-toggle button { border: 0; background: transparent; color: var(--cal-ink-2); width: 32px; height: 31px; display: inline-grid; place-items: center; padding: 0; }
.view-toggle button.active { background: var(--cal-accent-soft); color: var(--cal-accent-strong); }
.facet-bar { display: flex; align-items: center; gap: 7px; flex-wrap: wrap; padding: 9px 26px 0; flex-shrink: 0; }
.facet-count { margin-left: auto; font-size: 11px; color: var(--cal-ink-3); }
.link-btn { border: 0; background: transparent; color: var(--cal-accent-strong); font-size: 12px; cursor: pointer; padding: 4px 7px; border-radius: 6px; }
.link-btn:hover { background: var(--cal-hover); }
.lib-error { margin: 10px 26px 0; padding: 8px 12px; border-radius: 9px; background: color-mix(in srgb, var(--cal-danger) 12%, transparent); border: 1px solid color-mix(in srgb, var(--cal-danger) 35%, transparent); color: var(--cal-danger); font-size: 12px; display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-shrink: 0; }
.lib-error button { border: 0; background: transparent; color: inherit; display: inline-grid; place-items: center; padding: 0; }
.lib-status { margin: 10px 26px 0; display: flex; align-items: center; gap: 8px; color: var(--cal-ink-2); font-size: 12px; flex-shrink: 0; }
.lib-scroll { flex: 1; min-height: 0; overflow-y: auto; padding: 18px 26px 34px; }
.continue-block { margin-bottom: 22px; }
.continue-block h2 { margin: 0 0 10px; font-size: 15px; font-weight: 650; color: var(--cal-ink); }
.continue-row { display: grid; grid-template-columns: repeat(auto-fill, minmax(255px, 1fr)); gap: 14px; }
.continue-card { min-width: 0; display: flex; gap: 13px; align-items: center; height: 100%; text-align: left; border: 1px solid var(--cal-line); background: var(--cal-panel); border-radius: 14px; padding: 12px; cursor: pointer; transition: background 0.12s, border-color 0.12s; }
.continue-card:hover { background: var(--cal-hover); border-color: color-mix(in srgb, var(--cal-accent) 35%, var(--cal-line)); }
.continue-cover { width: 60px; height: 90px; flex: 0 0 60px; border-radius: 7px; overflow: hidden; background: var(--cal-side); display: grid; place-items: center; color: rgba(255, 255, 255, 0.9); font-size: 12px; font-weight: 700; box-shadow: 0 2px 8px rgba(0, 0, 0, 0.22); }
.continue-cover img { width: 100%; height: 100%; object-fit: cover; display: block; }
.continue-info { flex: 1; min-width: 0; align-self: stretch; display: flex; flex-direction: column; justify-content: center; gap: 4px; }
.continue-info strong { font-size: 13px; font-weight: 650; line-height: 1.35; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; white-space: normal; overflow: hidden; }
.continue-info span { font-size: 11px; color: var(--cal-ink-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.continue-bar { height: 4px; border-radius: 99px; background: var(--cal-hover); overflow: hidden; margin-top: 3px; }
.continue-bar div { height: 100%; background: var(--cal-accent); border-radius: 99px; }
.lib-state { min-height: 300px; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; color: var(--cal-ink-2); text-align: center; padding: 40px 16px; }
.lib-state strong { color: var(--cal-ink); font-size: 16px; }
.lib-state span { font-size: 13px; max-width: 420px; line-height: 1.5; }
.lib-state .btn { margin-top: 8px; }
.state-icon { width: 68px; height: 68px; border-radius: 50%; background: var(--cal-side); display: grid; place-items: center; color: var(--cal-ink-2); margin-bottom: 4px; }
.book-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(148px, 1fr)); gap: 24px 18px; }
.book-card { display: flex; flex-direction: column; gap: 3px; min-width: 0; padding: 7px; border-radius: 12px; cursor: pointer; outline: none; transition: background 0.12s; }
.book-card:hover, .book-card:focus-visible { background: var(--cal-hover); }
.book-cover { position: relative; width: 100%; aspect-ratio: 2 / 3; border-radius: 9px; overflow: hidden; background: #3a3f4b; display: grid; place-items: center; box-shadow: 0 3px 12px rgba(0, 0, 0, 0.22); margin-bottom: 4px; }
.book-cover img { width: 100%; height: 100%; object-fit: cover; display: block; }
.cover-initials { font-size: 28px; font-weight: 700; color: rgba(255, 255, 255, 0.92); letter-spacing: 0.04em; user-select: none; }
.cover-badge { position: absolute; top: 7px; left: 7px; background: rgba(0, 0, 0, 0.68); color: #fff; font-size: 10px; font-weight: 650; padding: 2px 7px; border-radius: 999px; backdrop-filter: blur(4px); }
.cover-badge.finished { background: var(--cal-success, #0a7736); }
.cover-info { position: absolute; top: 6px; right: 6px; width: 28px; height: 28px; border: 0; border-radius: 8px; background: rgba(0, 0, 0, 0.6); color: #fff; display: inline-grid; place-items: center; padding: 0; opacity: 0.88; backdrop-filter: blur(4px); }
.cover-info:hover { background: rgba(0, 0, 0, 0.82); opacity: 1; }
.cover-progress { position: absolute; left: 0; right: 0; bottom: 0; height: 4px; background: rgba(0, 0, 0, 0.35); }
.cover-progress div { height: 100%; background: var(--cal-accent); }
.book-title { font-size: 13px; font-weight: 650; line-height: 1.3; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; margin-top: 2px; color: var(--cal-ink); }
.book-author { font-size: 12px; color: var(--cal-ink-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.book-series { font-size: 11px; color: var(--cal-accent-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.book-meta-row { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; margin-top: 2px; min-height: 18px; }
.mini-rating { display: inline-flex; align-items: center; gap: 2px; font-size: 10px; font-weight: 650; color: var(--cal-accent); background: var(--cal-chip-bg); border-radius: 999px; padding: 1px 6px; }
.tag-chip { border: 1px solid var(--cal-tag-border); background: var(--cal-tag-bg); color: var(--cal-ink-2); border-radius: 999px; padding: 1px 6px; font-size: 10px; line-height: 1.5; cursor: pointer; max-width: 110px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.tag-chip:hover { border-color: var(--cal-accent); color: var(--cal-accent-strong); }
.more-tags { font-size: 10px; color: var(--cal-ink-3); }
.book-list { display: flex; flex-direction: column; gap: 4px; }
.book-row { display: flex; align-items: center; gap: 12px; padding: 8px 10px; border: 1px solid transparent; border-radius: 11px; cursor: pointer; outline: none; }
.book-row:hover, .book-row:focus-visible { background: var(--cal-hover); border-color: var(--cal-line-2); }
.row-cover { width: 42px; height: 60px; flex: 0 0 42px; border-radius: 6px; overflow: hidden; display: grid; place-items: center; color: rgba(255, 255, 255, 0.9); font-size: 11px; font-weight: 700; }
.row-cover img { width: 100%; height: 100%; object-fit: cover; display: block; }
.row-main { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.row-main strong { font-size: 13px; font-weight: 650; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.row-author { font-size: 12px; color: var(--cal-ink-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.row-tags { display: flex; gap: 4px; align-items: center; flex-wrap: wrap; margin-top: 1px; }
.row-side { display: flex; flex-direction: column; align-items: flex-end; gap: 4px; flex: 0 0 118px; }
.row-status { font-size: 11px; color: var(--cal-ink-2); }
.row-status.finished { color: var(--cal-success); font-weight: 600; }
.row-status.reading { color: var(--cal-accent-strong); font-weight: 600; }
.row-progress { width: 92px; height: 3px; border-radius: 99px; background: var(--cal-hover); overflow: hidden; }
.row-progress div { height: 100%; background: var(--cal-accent); }
.row-info { border: 0; background: transparent; color: var(--cal-ink-2); width: 30px; height: 30px; border-radius: 8px; display: inline-grid; place-items: center; flex: 0 0 30px; padding: 0; }
.row-info:hover { background: var(--cal-side); color: var(--cal-ink); }
.pager { display: flex; align-items: center; justify-content: center; gap: 14px; margin-top: 26px; color: var(--cal-ink-2); font-size: 12px; }
.drop-overlay { position: absolute; inset: 12px; z-index: 90; border: 2px dashed var(--cal-accent); border-radius: 18px; background: color-mix(in srgb, var(--cal-bg) 88%, var(--cal-accent)); display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; color: var(--cal-accent-strong); pointer-events: none; }
.drop-overlay strong { font-size: 17px; }
.drop-overlay span { font-size: 13px; color: var(--cal-ink-2); }
.spin { animation: spin 1s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
@media (max-width: 760px) {
  .lib-head { padding: 14px 14px 8px; flex-wrap: wrap; }
  .lib-toolbar { padding: 4px 14px 10px; }
  .facet-bar { padding: 9px 14px 0; }
  .lib-error, .lib-status { margin-left: 14px; margin-right: 14px; }
  .lib-scroll { padding: 14px 14px 26px; }
  .toolbar-right { min-width: 0; flex-basis: 100%; justify-content: flex-start; }
  .book-grid { grid-template-columns: repeat(auto-fill, minmax(120px, 1fr)); gap: 16px 12px; }
  .lib-actions .btn.ghost { display: none; }
  .row-side { flex-basis: auto; }
  .row-progress { width: 52px; }
}

.lib-head { padding: 22px 30px 14px; align-items: center; }
.head-left { display: flex; align-items: center; gap: 10px; min-width: 0; }
.books-app { font-size: 16px; line-height: 1.55; }
.lib-heading h1 { font-family: var(--cal-font-display, Georgia, serif); font-size: 34px; line-height: 1.15; font-weight: 400; letter-spacing: 0; }
.lib-heading p { font-size: 14px; line-height: 1.55; margin-top: 5px; }
.lib-body { display: flex; flex: 1; min-height: 0; }
.lib-main { flex: 1; min-width: 0; display: flex; flex-direction: column; min-height: 0; }
.lib-sidebar { width: 262px; flex: 0 0 262px; background: var(--cal-side); border-right: 1px solid var(--cal-line); display: flex; flex-direction: column; min-height: 0; }
.side-brand { display: flex; align-items: center; gap: 10px; padding: 16px 16px 10px; flex-shrink: 0; }
.brand-mark { width: 36px; height: 36px; border-radius: 10px; background: var(--cal-accent); color: var(--cal-accent-contrast); display: grid; place-items: center; flex-shrink: 0; }
.brand-text { display: flex; flex-direction: column; line-height: 1.2; }
.brand-text strong { font-family: var(--cal-font-display, Georgia, serif); font-weight: 400; font-size: 21px; }
.brand-text span { font-size: 12px; color: var(--cal-ink-2); }
.side-scroll { flex: 1; min-height: 0; overflow-y: auto; padding: 4px 10px 12px; }
.side-caption { text-transform: uppercase; font-size: 11.5px; letter-spacing: 0.08em; font-weight: 800; color: var(--cal-ink-2); padding: 12px 8px 5px; }
.side-nav { display: flex; flex-direction: column; gap: 2px; }
.side-row { display: flex; align-items: center; gap: 9px; width: 100%; border: 0; background: transparent; color: var(--cal-ink); text-align: left; padding: 8px 9px; border-radius: 9px; font-size: 14.5px; line-height: 1.35; font-weight: 400; cursor: pointer; }
.side-row:hover { background: var(--cal-hover); }
.side-row.active { background: var(--cal-accent-soft); color: var(--cal-accent-strong); font-weight: 600; }
.side-row svg { flex-shrink: 0; }
.side-label { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.side-count { font-size: 12px; color: var(--cal-ink-2); font-variant-numeric: tabular-nums; background: color-mix(in srgb, var(--cal-ink) 8%, transparent); border-radius: 999px; padding: 1px 7px; min-width: 18px; text-align: center; flex-shrink: 0; }
.side-row.active .side-count { background: color-mix(in srgb, var(--cal-accent) 18%, transparent); color: inherit; }
.side-group { margin-top: 2px; }
.group-head { display: flex; align-items: center; gap: 9px; width: 100%; border: 0; background: transparent; color: var(--cal-ink); padding: 9px; border-radius: 9px; font-size: 14px; font-weight: 600; text-align: left; cursor: pointer; }
.group-head:hover { background: var(--cal-hover); }
.group-head > span:first-of-type { flex: 1; }
.group-count { font-size: 11.5px; color: var(--cal-ink-3); font-weight: 600; }
.group-chevron { color: var(--cal-ink-3); transition: transform 0.15s ease; }
.group-chevron.closed { transform: rotate(-90deg); }
.group-items { display: flex; flex-direction: column; gap: 1px; padding: 2px 0 4px 6px; }
.side-row.sub { padding: 6px 8px; font-size: 14px; color: var(--cal-ink-2); }
.side-row.sub:hover { color: var(--cal-ink); }
.side-row.sub.active { color: var(--cal-accent-strong); background: color-mix(in srgb, var(--cal-accent) 10%, transparent); }
.facet-dot { width: 5px; height: 5px; border-radius: 50%; background: var(--cal-ink-3); flex-shrink: 0; opacity: 0.6; }
.side-row.sub.active .facet-dot { background: var(--cal-accent); opacity: 1; }
.side-footer { padding: 12px; border-top: 1px solid var(--cal-line); display: flex; flex-direction: column; gap: 7px; flex-shrink: 0; }
.btn { font-size: 14px; padding: 8px 13px; font-weight: 600; }
.btn.wide { width: 100%; justify-content: center; padding: 9px 12px; }
.side-backdrop { display: none; }
.sidebar-toggle { display: none; border: 1px solid var(--cal-line); background: var(--cal-panel); color: var(--cal-ink); width: 36px; height: 36px; border-radius: 9px; align-items: center; justify-content: center; padding: 0; flex-shrink: 0; }
.lib-toolbar { border-bottom: 1px solid var(--cal-line); padding: 12px 30px; margin: 0; display: flex; align-items: center; justify-content: flex-end; flex-shrink: 0; }
.toolbar-right { min-width: 0; flex: 1; max-width: none; justify-content: flex-end; }
.lib-search { max-width: 480px; }
.lib-search input { font-size: 14.5px; padding: 9px 12px 9px 34px; border-radius: 10px; }
.lib-select { font-size: 14px; padding: 9px 10px; border-radius: 10px; }
.view-toggle button { width: 36px; height: 36px; }
.lib-scroll { padding: 22px 30px 40px; }
.lib-error, .lib-status { margin-left: 30px; margin-right: 30px; font-size: 13.5px; }
.continue-block h2 { font-family: var(--cal-font-display, Georgia, serif); font-size: 23px; font-weight: 400; line-height: 1.25; margin-bottom: 14px; }
.continue-card { padding: 12px; gap: 13px; border-radius: 14px; }
.continue-cover { width: 60px; height: 90px; flex-basis: 60px; }
.continue-info strong { font-size: 15.5px; font-weight: 600; }
.continue-info span { font-size: 13px; line-height: 1.45; }
.continue-bar { height: 5px; }
.book-grid { grid-template-columns: repeat(auto-fill, minmax(172px, 1fr)); gap: 28px 22px; }
.book-card { padding: 9px; gap: 4px; }
.book-title { font-size: 16.5px; font-weight: 600; line-height: 1.35; }
.book-author { font-size: 14px; line-height: 1.5; }
.book-series { font-size: 13px; font-weight: 500; }
.book-meta-row { margin-top: 5px; gap: 5px; min-height: 22px; }
.tag-chip { font-size: 12px; padding: 2px 8px; }
.mini-rating { font-size: 12px; padding: 2px 7px; gap: 3px; }
.more-tags { font-size: 12px; }
.cover-badge { font-size: 11.5px; padding: 3px 8px; }
.cover-initials { font-size: 30px; }
.row-cover { width: 48px; height: 68px; flex-basis: 48px; }
.row-main strong { font-size: 16px; font-weight: 600; line-height: 1.35; }
.row-author { font-size: 14px; }
.row-tags { margin-top: 3px; gap: 5px; }
.row-side { flex-basis: 140px; }
.row-status { font-size: 12.5px; }
.row-progress { width: 112px; height: 4px; }
.lib-state strong { font-size: 18px; }
.lib-state span { font-size: 14.5px; line-height: 1.6; }
.link-btn { font-size: 13.5px; }
@media (max-width: 900px) {
  .sidebar-toggle { display: inline-flex; }
  .lib-head { padding: 16px 16px 10px; }
  .lib-heading h1 { font-size: 28px; }
  .lib-body { position: relative; }
  .lib-sidebar { position: absolute; top: 0; bottom: 0; left: 0; z-index: 120; transform: translateX(-102%); transition: transform 0.2s ease; box-shadow: 8px 0 24px rgba(0, 0, 0, 0.2); width: min(284px, 86vw); flex-basis: auto; }
  .lib-sidebar.open { transform: none; }
  .side-backdrop { display: block; position: absolute; inset: 0; z-index: 110; background: rgba(0, 0, 0, 0.4); }
  .lib-toolbar { padding: 10px 14px; }
  .lib-scroll { padding: 16px 14px 30px; }
  .lib-error, .lib-status { margin-left: 14px; margin-right: 14px; }
  .toolbar-right { flex-wrap: wrap; }
  .lib-search { max-width: none; flex: 1 1 180px; }
  .book-grid { grid-template-columns: repeat(auto-fill, minmax(132px, 1fr)); gap: 20px 14px; }
  .book-title { font-size: 15.5px; }
  .row-side { flex-basis: auto; }
  .row-progress { width: 60px; }
}

.grid-heading { grid-column: 1 / -1; margin: 0 0 4px; font-family: var(--cal-font-display, Georgia, serif); font-size: 21px; line-height: 1.25; font-weight: 400; color: var(--cal-ink); }
.book-list .grid-heading { margin: 0 0 8px 4px; }
.continue-block { margin-bottom: 24px; }
.side-scroll { padding-bottom: 22px; }
.side-footer { box-shadow: 0 -1px 0 var(--cal-line); }

.lib-sidebar { width: var(--side-w, 262px); flex: 0 0 var(--side-w, 262px); position: relative; }
.lib-sidebar.resizing { cursor: col-resize; }
.side-resizer { position: absolute; top: 0; bottom: 0; right: -3px; width: 6px; cursor: col-resize; z-index: 130; touch-action: none; background: transparent; transition: background 0.12s ease; }
.side-resizer:hover, .side-resizer:active, .lib-sidebar.resizing .side-resizer { background: var(--cal-accent); opacity: 0.55; }
.books-app, .books-app * { scrollbar-width: none; -ms-overflow-style: none; }
.books-app *::-webkit-scrollbar { width: 0; height: 0; display: none; }
@media (max-width: 900px) {
  .lib-sidebar { width: min(284px, 86vw) !important; flex: 0 0 auto !important; }
  .side-resizer { display: none; }
}

.side-brand { padding: 14px 16px 8px; }

.lib-toolbar { justify-content: space-between; padding: 10px 30px; }
.toolbar-right { flex: 1; }
.side-scroll { padding: 4px 10px 22px; }
.side-caption { padding: 8px 8px 5px; }
</style>
