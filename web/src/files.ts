import { useClientService, useSpacesStore } from '@opencloud-eu/web-pkg'
import type { Resource, SpaceResource } from '@opencloud-eu/web-client'
import type { EpubFileInfo } from './types'

export const BOOKS_FOLDER = '/Books'
export const MAX_SCAN_DEPTH = 6

type ClientService = ReturnType<typeof useClientService>
type SpacesStore = ReturnType<typeof useSpacesStore>

export function bookKey(space: SpaceResource, path: string): string {
  return `${space.id}:${path}`
}

export function pathForKey(key: string): string {
  const idx = key.indexOf(':')
  return idx >= 0 ? key.slice(idx + 1) : key
}

function resourcePath(base: string, resource: Resource): string {
  if (resource.path) return resource.path
  const name = resource.name || resource.id
  return `${base.replace(/\/$/, '')}/${name}`
}

function parseMtime(resource: Resource): number {
  if (resource.mdate) {
    const parsed = Date.parse(resource.mdate)
    if (Number.isFinite(parsed)) return Math.floor(parsed / 1000)
  }
  return 0
}

export async function getPersonalSpace(client: ClientService, spacesStore: SpacesStore): Promise<SpaceResource> {
  if (!spacesStore.spacesInitialized) {
    await spacesStore.loadSpaces({ graphClient: client.graphAuthenticated })
  }
  const space = spacesStore.spaces.find((s) => s.driveType === 'personal')
  if (!space) {
    await spacesStore.loadSpaces({ graphClient: client.graphAuthenticated })
  }
  const found = spacesStore.spaces.find((s) => s.driveType === 'personal')
  if (!found) throw new Error('Personal space is not available')
  return found
}

export async function ensureBooksFolder(space: SpaceResource, client: ClientService): Promise<void> {
  try {
    await client.webdav.listFiles(space, { path: BOOKS_FOLDER }, { depth: 0 })
    return
  } catch (e) {
    const status = (e as { statusCode?: number; response?: { status?: number } })?.statusCode ?? (e as { response?: { status?: number } })?.response?.status
    if (status !== 404) throw e
  }
  try {
    await client.webdav.createFolder(space, { path: BOOKS_FOLDER, fetchFolder: false })
  } catch (e) {
    const status = (e as { statusCode?: number; response?: { status?: number } })?.statusCode ?? (e as { response?: { status?: number } })?.response?.status
    if (status !== 405 && status !== 409) throw e
  }
}

export async function scanEpubFiles(space: SpaceResource, client: ClientService): Promise<EpubFileInfo[]> {
  const files: EpubFileInfo[] = []
  async function walk(path: string, depth: number): Promise<void> {
    if (depth > MAX_SCAN_DEPTH) return
    const result = await client.webdav.listFiles(space, { path }, { depth: 1 })
    const children = result.children || []
    for (const child of children) {
      const childPath = resourcePath(path, child)
      if (child.isFolder) {
        await walk(childPath, depth + 1)
        continue
      }
      const name = child.name || childPath.split('/').pop() || ''
      if (!name.toLowerCase().endsWith('.epub')) continue
      files.push({
        key: bookKey(space, childPath),
        path: childPath,
        name,
        size: Number(child.size) || 0,
        mtime: parseMtime(child),
        etag: child.etag || undefined
      })
    }
  }
  await walk(BOOKS_FOLDER, 0)
  files.sort((a, b) => a.path.localeCompare(b.path))
  return files
}

async function toArrayBuffer(value: unknown): Promise<ArrayBuffer> {
  if (value instanceof ArrayBuffer) return value
  if (ArrayBuffer.isView(value)) {
    const view = value as ArrayBufferView
    return view.buffer.slice(view.byteOffset, view.byteOffset + view.byteLength) as ArrayBuffer
  }
  if (value instanceof Blob) return await value.arrayBuffer()
  return new ArrayBuffer(0)
}

export async function readEpubBytes(space: SpaceResource, path: string, client: ClientService): Promise<ArrayBuffer> {
  const response = await client.webdav.getFileContents(space, { path }, { responseType: 'arraybuffer' })
  return await toArrayBuffer(response.body)
}

export async function uploadEpubFile(space: SpaceResource, filename: string, bytes: ArrayBuffer, client: ClientService): Promise<string> {
  await ensureBooksFolder(space, client)
  const safeName = filename.replace(/[\\/]/g, '_').trim() || 'book.epub'
  const path = `${BOOKS_FOLDER}/${safeName}`
  await client.webdav.putFileContents(space, { path, content: bytes, overwrite: true })
  return path
}

export async function deleteEpubFile(space: SpaceResource, path: string, client: ClientService): Promise<void> {
  await client.webdav.deleteFile(space, { path })
}
