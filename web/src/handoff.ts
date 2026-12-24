export interface HandoffRecord {
  ticket: string
  bookKey: string
  filename: string
  title: string
  author: string
  bytes: ArrayBuffer
  createdAt: number
}

const DB_NAME = 'ocbooks-handoff'
const STORE = 'handoffs'

function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 1)
    req.onupgradeneeded = () => {
      const db = req.result
      if (!db.objectStoreNames.contains(STORE)) db.createObjectStore(STORE, { keyPath: 'ticket' })
    }
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error || new Error('IndexedDB unavailable'))
  })
}

function txDone(tx: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error || new Error('IndexedDB transaction failed'))
    tx.onabort = () => reject(tx.error || new Error('IndexedDB transaction aborted'))
  })
}

export async function saveHandoff(record: HandoffRecord): Promise<void> {
  const db = await openDb()
  try {
    const tx = db.transaction(STORE, 'readwrite')
    tx.objectStore(STORE).put(record)
    await txDone(tx)
  } finally {
    db.close()
  }
}

export async function takeHandoff(ticket: string): Promise<HandoffRecord | null> {
  const db = await openDb()
  try {
    const tx = db.transaction(STORE, 'readwrite')
    const store = tx.objectStore(STORE)
    const req = store.get(ticket)
    let result: HandoffRecord | null = null
    req.onsuccess = () => {
      result = (req.result as HandoffRecord | undefined) || null
      if (result) store.delete(ticket)
    }
    await txDone(tx)
    return result
  } finally {
    db.close()
  }
}
