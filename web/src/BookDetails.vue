<template>
  <div class="details-backdrop" @click.self="$emit('close')">
    <aside class="details-drawer" role="dialog" aria-label="Book details">
      <header class="details-head">
        <strong>{{ editing ? 'Edit metadata' : 'Book details' }}</strong>
        <button class="icon-btn" title="Close" @click="$emit('close')"><X :size="18" /></button>
      </header>

      <div class="details-body">
        <div v-if="error" class="details-error">{{ error }}</div>

        <template v-if="!editing">
          <div class="details-hero">
            <div class="details-cover">
              <img v-if="coverUrl" :src="coverUrl" alt="">
              <span v-else>{{ initials }}</span>
            </div>
            <div class="details-title-block">
              <h2>{{ displayTitle }}</h2>
              <p>{{ authorsText }}</p>
              <div class="details-status-row">
                <span class="status-pill" :class="statusClass">{{ statusLabel }}</span>
                <div v-if="book.rating" class="rating-readonly" :title="`${book.rating} / 5`">
                  <Star v-for="n in 5" :key="n" :size="15" :fill="n <= book.rating ? 'currentColor' : 'none'" :class="{ on: n <= book.rating }" />
                </div>
              </div>
              <div class="details-actions">
                <button class="d-btn primary" @click="$emit('read', book)"><BookOpen :size="16" /> Read</button>
                <button v-if="isFinished" class="d-btn" :disabled="saving" @click="setFinished(false)"><RotateCcw :size="15" /> Mark as unfinished</button>
                <button v-else class="d-btn" :disabled="saving" @click="setFinished(true)"><CheckCheck :size="15" /> Mark as finished</button>
                <button class="d-btn" @click="startEdit"><Pencil :size="15" /> Edit metadata</button>
                <button class="d-btn danger" :disabled="saving" @click="$emit('remove', book)"><Trash2 :size="15" /> Remove</button>
              </div>
            </div>
          </div>

          <div v-if="book.progress > 0" class="progress-block">
            <div class="progress-label"><span>Reading progress</span><strong>{{ Math.round(book.progress * 100) }}%</strong></div>
            <div class="progress-track"><div :style="{ width: `${Math.round(book.progress * 100)}%` }" /></div>
            <span v-if="book.chapter" class="progress-chapter">{{ book.chapter }}</span>
          </div>

          <section class="meta-section">
            <h3>Rating</h3>
            <div class="rating-picker" role="radiogroup" aria-label="Rating">
              <button
                v-for="n in 5"
                :key="n"
                class="star-btn"
                :class="{ on: n <= (book.rating || 0) }"
                :title="`${n} star${n === 1 ? '' : 's'}`"
                :disabled="saving"
                @click="setRating(n)"
              >
                <Star :size="23" :fill="n <= (book.rating || 0) ? 'currentColor' : 'none'" />
              </button>
              <button v-if="book.rating" class="link-btn" :disabled="saving" @click="setRating(null)">Clear</button>
            </div>
          </section>

          <section class="meta-section">
            <h3>Tags &amp; subjects</h3>
            <div class="tag-list">
              <span v-for="tag in book.tags" :key="tag" class="tag-chip">
                {{ tag }}
                <button title="Remove tag" :disabled="saving" @click="removeTag(tag)"><X :size="11" /></button>
              </span>
              <span v-if="!book.tags.length" class="muted">No tags yet.</span>
            </div>
            <form class="tag-add" @submit.prevent="addTag">
              <input v-model="newTag" placeholder="Add tag or genre…" aria-label="Add tag">
              <button class="d-btn" type="submit" :disabled="saving || !newTag.trim()">Add</button>
            </form>
          </section>

          <section class="meta-section">
            <h3>Details</h3>
            <dl class="meta-list">
              <template v-for="row in metaRows" :key="row.label">
                <dt>{{ row.label }}</dt>
                <dd :class="{ muted: !row.value }">{{ row.value || '—' }}</dd>
              </template>
            </dl>
          </section>

          <section v-if="book.description" class="meta-section">
            <h3>Description</h3>
            <p class="description">{{ book.description }}</p>
          </section>
        </template>

        <form v-else class="edit-form" @submit.prevent="saveEdit">
          <label>Title<input v-model="form.title" type="text"></label>
          <label>Authors <small>comma separated</small><input v-model="form.authors" type="text"></label>
          <div class="form-row">
            <label>Series<input v-model="form.series" type="text"></label>
            <label class="narrow">Number<input v-model="form.series_index" type="number" min="0" step="0.1"></label>
          </div>
          <div class="form-row">
            <label>Publisher<input v-model="form.publisher" type="text"></label>
            <label>Language<input v-model="form.language" type="text" placeholder="en, vi…"></label>
          </div>
          <div class="form-row">
            <label>Published<input v-model="form.published_at" type="text" placeholder="2016-03-01"></label>
            <label>ISBN<input v-model="form.isbn" type="text"></label>
          </div>
          <label>Tags <small>comma separated</small><input v-model="form.tags" type="text"></label>
          <label>Description<textarea v-model="form.description" rows="6" /></label>
          <div class="edit-actions">
            <button class="d-btn" type="button" :disabled="saving" @click="editing = false">Cancel</button>
            <button class="d-btn primary" type="submit" :disabled="saving">{{ saving ? 'Saving…' : 'Save metadata' }}</button>
          </div>
        </form>

        <section v-if="!editing" class="meta-section file-info">
          <h3>File</h3>
          <dl class="meta-list">
            <dt>Filename</dt><dd>{{ book.filename || '—' }}</dd>
            <dt>Size</dt><dd>{{ formatSize(book.size_bytes) }}</dd>
          </dl>
        </section>
      </div>
    </aside>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { CheckCheck, BookOpen, Pencil, RotateCcw, Star, Trash2, X } from 'lucide-vue-next'
import type { ReaderApi } from './apiCore'
import type { Book, MetaPatch } from './types'

const props = defineProps<{
  book: Book
  coverUrl?: string
  api: ReaderApi
}>()

const emit = defineEmits<{
  close: []
  updated: [book: Book]
  read: [book: Book]
  remove: [book: Book]
}>()

const editing = ref(false)
const saving = ref(false)
const error = ref('')
const newTag = ref('')

const form = reactive({
  title: '',
  authors: '',
  series: '',
  series_index: '',
  publisher: '',
  language: '',
  published_at: '',
  isbn: '',
  tags: '',
  description: ''
})

watch(() => props.book.key, () => {
  editing.value = false
  error.value = ''
  newTag.value = ''
})

const displayTitle = computed(() => props.book.title?.trim() || props.book.filename.replace(/\.epub$/i, '') || 'Untitled book')
const authorsText = computed(() => props.book.authors?.length ? props.book.authors.join(', ') : props.book.author || 'Unknown author')
const initials = computed(() => {
  const words = displayTitle.value.split(/\s+/).filter(Boolean)
  return (words.slice(0, 2).map((w) => w[0]?.toUpperCase()).join('') || 'EP').slice(0, 2)
})
const isFinished = computed(() => props.book.progress >= 0.995)
const statusLabel = computed(() => {
  if (isFinished.value) return 'Finished'
  if (props.book.progress > 0) return `Reading ${Math.round(props.book.progress * 100)}%`
  return 'Unread'
})
const statusClass = computed(() => isFinished.value ? 'finished' : props.book.progress > 0 ? 'reading' : 'unread')
const metaRows = computed(() => [
  { label: 'Series', value: props.book.series ? `${props.book.series}${props.book.series_index ? ` #${formatNumber(props.book.series_index)}` : ''}` : '' },
  { label: 'Publisher', value: props.book.publisher },
  { label: 'Language', value: props.book.language },
  { label: 'Published', value: props.book.published_at },
  { label: 'ISBN', value: props.book.isbn }
])

function formatNumber(n: number): string {
  return Number.isInteger(n) ? String(n) : String(Math.round(n * 10) / 10)
}

function formatSize(bytes: number): string {
  if (!bytes) return '—'
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function splitList(value: string): string[] {
  return value.split(',').map((x) => x.trim()).filter(Boolean)
}

function startEdit() {
  form.title = props.book.title || ''
  form.authors = authorsText.value === 'Unknown author' ? '' : (props.book.authors?.length ? props.book.authors.join(', ') : props.book.author || '')
  form.series = props.book.series || ''
  form.series_index = props.book.series_index ? String(props.book.series_index) : ''
  form.publisher = props.book.publisher || ''
  form.language = props.book.language || ''
  form.published_at = props.book.published_at || ''
  form.isbn = props.book.isbn || ''
  form.tags = (props.book.tags || []).join(', ')
  form.description = props.book.description || ''
  error.value = ''
  editing.value = true
}

async function applyPatch(patch: MetaPatch): Promise<Book | null> {
  saving.value = true
  error.value = ''
  try {
    const res = await props.api.books.meta(props.book.key, patch)
    emit('updated', res.book)
    return res.book
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
    return null
  } finally {
    saving.value = false
  }
}

async function saveEdit() {
  const rawIndex = String(form.series_index ?? '').trim()
  const index = rawIndex === '' ? 0 : Number(rawIndex)
  const patch: MetaPatch = {
    title: form.title.trim(),
    authors: splitList(form.authors),
    series: form.series.trim(),
    series_index: Number.isFinite(index) && index > 0 ? index : 0,
    publisher: form.publisher.trim(),
    language: form.language.trim(),
    published_at: form.published_at.trim(),
    isbn: form.isbn.trim(),
    tags: splitList(form.tags),
    description: form.description.trim()
  }
  const updated = await applyPatch(patch)
  if (updated) editing.value = false
}

async function setRating(value: number | null) {
  if (value !== null && value === props.book.rating) value = null
  await applyPatch({ rating: value })
}

async function setFinished(finished: boolean) {
  saving.value = true
  error.value = ''
  try {
    await props.api.progress.save({
      key: props.book.key,
      cfi: props.book.cfi || '',
      percentage: finished ? 1 : 0,
      chapter: props.book.chapter || ''
    })
    emit('updated', { ...props.book, progress: finished ? 1 : 0 })
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}

async function addTag() {
  const tag = newTag.value.trim()
  if (!tag) return
  const lower = tag.toLowerCase()
  if (props.book.tags.some((t) => t.toLowerCase() === lower)) {
    newTag.value = ''
    return
  }
  await applyPatch({ tags: [...props.book.tags, tag] })
  newTag.value = ''
}

async function removeTag(tag: string) {
  await applyPatch({ tags: props.book.tags.filter((t) => t !== tag) })
}
</script>

<style scoped>
.details-backdrop { position: fixed; inset: 0; z-index: 80; background: rgba(0, 0, 0, 0.38); display: flex; justify-content: flex-end; }
.details-drawer { width: min(450px, 94vw); height: 100%; background: var(--cal-panel); color: var(--cal-ink); border-left: 1px solid var(--cal-line); box-shadow: -12px 0 40px rgba(0, 0, 0, 0.25); display: flex; flex-direction: column; font-family: var(--cal-font-sans); font-size: 14px; }
.details-head { display: flex; align-items: center; justify-content: space-between; padding: 13px 16px; border-bottom: 1px solid var(--cal-line); flex-shrink: 0; }
.details-head strong { font-size: 15px; font-weight: 650; }
.icon-btn { border: 0; background: transparent; color: var(--cal-ink-2); width: 30px; height: 30px; border-radius: 8px; display: inline-grid; place-items: center; cursor: pointer; padding: 0; }
.icon-btn:hover { background: var(--cal-hover); color: var(--cal-ink); }
.details-body { flex: 1; min-height: 0; overflow-y: auto; padding: 16px; display: flex; flex-direction: column; gap: 18px; }
.details-error { background: color-mix(in srgb, var(--cal-danger) 14%, transparent); border: 1px solid color-mix(in srgb, var(--cal-danger) 40%, transparent); color: var(--cal-danger); border-radius: 9px; padding: 8px 10px; font-size: 12px; }
.details-hero { display: flex; gap: 14px; align-items: flex-start; }
.details-cover { width: 118px; aspect-ratio: 2 / 3; flex: 0 0 118px; border-radius: 9px; overflow: hidden; background: linear-gradient(145deg, #5a574f, #35332e); display: grid; place-items: center; color: rgba(255, 255, 255, 0.92); font-size: 26px; font-weight: 700; box-shadow: var(--cal-shadow); }
.details-cover img { width: 100%; height: 100%; object-fit: cover; display: block; }
.details-title-block { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 7px; }
.details-title-block h2 { margin: 0; font-size: 18px; line-height: 1.25; font-weight: 700; letter-spacing: -0.01em; }
.details-title-block p { margin: 0; color: var(--cal-ink-2); font-size: 13px; line-height: 1.35; }
.details-status-row { display: flex; align-items: center; gap: 9px; flex-wrap: wrap; }
.status-pill { font-size: 11px; font-weight: 650; border-radius: 999px; padding: 2px 8px; background: var(--cal-chip-bg); color: var(--cal-accent-strong); }
.status-pill.finished { background: color-mix(in srgb, var(--cal-success) 16%, transparent); color: var(--cal-success); }
.status-pill.unread { background: var(--cal-hover); color: var(--cal-ink-2); }
.rating-readonly { display: inline-flex; color: var(--cal-line); }
.rating-readonly svg.on { color: var(--cal-accent); }
.details-actions { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 3px; }
.d-btn { border: 1px solid var(--cal-line); background: var(--cal-panel); color: var(--cal-ink); border-radius: 8px; padding: 6px 10px; font-size: 12px; font-weight: 500; cursor: pointer; display: inline-flex; align-items: center; gap: 5px; }
.d-btn:hover:not(:disabled) { background: var(--cal-hover); }
.d-btn.primary { background: var(--cal-accent); border-color: transparent; color: var(--cal-accent-contrast); font-weight: 650; }
.d-btn.primary:hover:not(:disabled) { background: var(--cal-accent-hover); }
.d-btn.danger { color: var(--cal-danger); }
.d-btn:disabled { opacity: 0.55; cursor: default; }
.progress-block { display: flex; flex-direction: column; gap: 5px; }
.progress-label { display: flex; justify-content: space-between; font-size: 12px; color: var(--cal-ink-2); }
.progress-label strong { color: var(--cal-ink); font-weight: 600; font-variant-numeric: tabular-nums; }
.progress-track { height: 5px; border-radius: 99px; background: var(--cal-hover); overflow: hidden; }
.progress-track div { height: 100%; background: var(--cal-accent); border-radius: 99px; }
.progress-chapter { font-size: 11px; color: var(--cal-ink-2); }
.meta-section h3 { margin: 0 0 8px; font-size: 11px; font-weight: 650; letter-spacing: 0.07em; text-transform: uppercase; color: var(--cal-ink-2); }
.rating-picker { display: flex; align-items: center; gap: 2px; }
.star-btn { border: 0; background: transparent; color: var(--cal-line); padding: 2px; display: inline-grid; place-items: center; cursor: pointer; border-radius: 6px; }
.star-btn:hover:not(:disabled) { background: var(--cal-hover); }
.star-btn.on { color: var(--cal-accent); }
.link-btn { border: 0; background: transparent; color: var(--cal-accent-strong); font-size: 12px; cursor: pointer; margin-left: 8px; padding: 3px 5px; border-radius: 6px; }
.link-btn:hover { background: var(--cal-hover); }
.tag-list { display: flex; flex-wrap: wrap; gap: 5px; }
.tag-chip { display: inline-flex; align-items: center; gap: 3px; background: var(--cal-tag-bg); border: 1px solid var(--cal-tag-border); color: var(--cal-ink-2); border-radius: 999px; padding: 2px 4px 2px 9px; font-size: 11px; }
.tag-chip button { border: 0; background: transparent; color: inherit; display: inline-grid; place-items: center; padding: 2px; border-radius: 50%; cursor: pointer; opacity: 0.7; }
.tag-chip button:hover { opacity: 1; background: var(--cal-hover); }
.tag-add { display: flex; gap: 6px; margin-top: 8px; }
.tag-add input { flex: 1; min-width: 0; border: 1px solid var(--cal-line); background: var(--cal-input); color: var(--cal-ink); border-radius: 8px; padding: 6px 8px; font-size: 12px; outline: none; }
.tag-add input:focus { border-color: var(--cal-accent); }
.muted { color: var(--cal-ink-3); }
.meta-list { display: grid; grid-template-columns: 92px 1fr; gap: 7px 10px; margin: 0; font-size: 12px; }
.meta-list dt { color: var(--cal-ink-2); }
.meta-list dd { margin: 0; color: var(--cal-ink); word-break: break-word; }
.description { margin: 0; font-size: 13px; line-height: 1.6; color: var(--cal-ink-2); white-space: pre-wrap; overflow-wrap: anywhere; }
.file-info { border-top: 1px solid var(--cal-line); padding-top: 14px; }
.edit-form { display: flex; flex-direction: column; gap: 11px; }
.edit-form label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; color: var(--cal-ink-2); font-weight: 500; }
.edit-form label small { font-weight: 400; opacity: 0.75; }
.edit-form input, .edit-form textarea { border: 1px solid var(--cal-line); background: var(--cal-input); color: var(--cal-ink); border-radius: 8px; padding: 7px 9px; font-size: 13px; font-family: inherit; outline: none; width: 100%; box-sizing: border-box; }
.edit-form input:focus, .edit-form textarea:focus { border-color: var(--cal-accent); }
.edit-form textarea { resize: vertical; line-height: 1.5; }
.form-row { display: flex; gap: 9px; }
.form-row label { flex: 1; min-width: 0; }
.form-row label.narrow { flex: 0 0 100px; }
.edit-actions { display: flex; justify-content: flex-end; gap: 8px; padding-top: 3px; }
@media (max-width: 560px) { .details-drawer { width: 100vw; } .details-cover { width: 96px; flex-basis: 96px; } }

.details-drawer { font-size: 15.5px; line-height: 1.55; }
.details-head strong { font-size: 16px; font-weight: 600; }
.details-title-block h2 { font-size: 23px; line-height: 1.25; font-weight: 600; }
.details-title-block p { font-size: 14.5px; line-height: 1.45; }
.status-pill { font-size: 12px; padding: 3px 9px; }
.d-btn { font-size: 13.5px; padding: 7px 11px; border-radius: 9px; }
.meta-section h3 { font-size: 12px; font-weight: 800; letter-spacing: 0.07em; margin-bottom: 10px; }
.meta-list { grid-template-columns: 104px 1fr; gap: 9px 12px; font-size: 14px; line-height: 1.5; }
.description { font-size: 15px; line-height: 1.7; }
.tag-chip { font-size: 12px; }
.tag-add input { font-size: 13.5px; padding: 7px 9px; }
.edit-form label { font-size: 13px; gap: 5px; }
.edit-form input, .edit-form textarea { font-size: 14.5px; padding: 8px 10px; }
.progress-label { font-size: 13px; }
.progress-chapter { font-size: 12.5px; }
.link-btn { font-size: 13px; }
@media (max-width: 560px) { .details-drawer { font-size: 15px; } }

.details-drawer, .details-drawer * { scrollbar-width: none; -ms-overflow-style: none; }
.details-drawer *::-webkit-scrollbar { width: 0; height: 0; display: none; }
</style>
