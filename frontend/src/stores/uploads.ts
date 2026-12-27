import { defineStore } from 'pinia'
import { computed, ref, shallowRef, watch, type InjectionKey } from 'vue'

import { API_BASE, notifyUnauthorized, UPLOAD_OWNER_HEADER, type UploadResult } from '../api/client'
import { t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import { useAuthStore } from './auth'
import { useNoticesStore } from './notices'
import { usePhotosStore } from './photos'

// Opens the upload dialog of the Upload button in the app bar. App provides it,
// so that a page can offer the same choice, as the empty timeline does.
export const pickUploadsKey: InjectionKey<() => void> = Symbol('pickUploads')

// The album files go into, or null for the library only.
export interface UploadAlbum {
  id: number
  name: string
}

export interface UploadSession {
  owner: number
  signal: AbortSignal
}

const CONCURRENCY = 3
const MAX_ATTEMPTS = 3
const RETRY_DELAY_MS = 2000

interface Upload {
  file: File
  album: UploadAlbum | null
}

export interface FailedUpload extends Upload {
  error: string
}

// Failures worth another try, as opposed to a file the server will always refuse.
class RetryableError extends Error {}
class SessionEndedError extends Error {}
// The album of the upload was deleted, or is no longer the user's.
class AlbumGoneError extends Error {}

export const useUploadsStore = defineStore('uploads', () => {
  const auth = useAuthStore()
  const total = ref(0)
  const done = ref(0)
  const duplicates = ref(0)
  const restored = ref(0)
  // Files saved whose previews wait for free disk space on the server.
  const waiting = ref(0)
  // Bytes of every file added since the panel was last empty, and of the
  // files that are finished or failed. sending holds the bytes sent so far of
  // each file on its way, so that the bar moves within a large file too.
  const totalBytes = ref(0)
  const endedBytes = ref(0)
  const sending = ref(new Map<Upload, number>())
  // The paths of files in chosen or dropped folders that are not photos or videos.
  const skipped = shallowRef<string[]>([])
  const failures = shallowRef<FailedUpload[]>([])
  const active = ref(0)
  // The album the uploads since the panel was last empty go into: null when
  // some go into the library only, or into different albums.
  const album = shallowRef<UploadAlbum | null>(null)
  // Changes each time a file lands in an album, so that the album page can update.
  const landed = shallowRef<{ album: number } | null>(null)

  // The upload dialog, and the album it opens with.
  const dialogOpen = ref(false)
  const dialogAlbum = shallowRef<UploadAlbum | null>(null)

  function openDialog(into: UploadAlbum | null = null) {
    dialogAlbum.value = into
    dialogOpen.value = true
  }

  const running = computed(() => active.value > 0)
  const visible = computed(() => total.value > 0)
  const sentBytes = computed(() => {
    let sent = endedBytes.value
    for (const loaded of sending.value.values()) {
      sent += loaded
    }
    return Math.min(sent, totalBytes.value)
  })
  const progress = computed(() => (totalBytes.value ? (sentBytes.value / totalBytes.value) * 100 : 0))

  let queue: Upload[] = []
  let controller = new AbortController()
  // What a session that ended left unsent, by the account that chose the files. It is shown to
  // that account only, and lasts as long as the page.
  const unsent = new Map<number, FailedUpload[]>()
  // Set while the user signs out, which they confirmed cancels the uploads.
  const leaving = ref(false)

  function session(): UploadSession | null {
    return auth.user ? { owner: auth.user.id, signal: controller.signal } : null
  }

  function resetSummary() {
    total.value = 0
    done.value = 0
    duplicates.value = 0
    restored.value = 0
    waiting.value = 0
    totalBytes.value = 0
    endedBytes.value = 0
    skipped.value = []
    failures.value = []
    album.value = null
  }

  watch(() => auth.user?.id, (id, previous) => {
    if (previous !== undefined && !leaving.value) {
      // In flight, queued, and failed before, which keep their reason: none of them is in the library for certain.
      const notSent = t('uploads.notSent')
      const left = [...[...sending.value.keys(), ...queue].map(({ file, album }) => ({ file, album, error: notSent })), ...failures.value]
      if (left.length > 0) {
        unsent.set(previous, left)
        useNoticesStore().notify(t('uploads.sessionEnded', { n: left.length }), 'error')
      }
    }
    controller.abort()
    controller = new AbortController()
    queue = []
    active.value = 0
    sending.value.clear()
    landed.value = null
    dialogOpen.value = false
    dialogAlbum.value = null
    resetSummary()
    const left = id === undefined ? undefined : unsent.get(id)
    if (left) {
      unsent.delete(id!)
      total.value = left.length
      totalBytes.value = endedBytes.value = bytes(left.map((u) => u.file))
      failures.value = left
    }
  }, { flush: 'sync' })

  function add(files: File[], into: UploadAlbum | null = null, skippedFiles: string[] = []) {
    if (!auth.user) return
    if (files.length === 0) {
      if (skippedFiles.length > 0) {
        useNoticesStore().notify(t('uploads.nothing'), 'warning')
      }
      return
    }
    if (!running.value) {
      resetSummary()
      album.value = into
    } else if (album.value?.id !== into?.id) {
      album.value = null
    }
    total.value += files.length
    totalBytes.value += bytes(files)
    skipped.value = [...skipped.value, ...skippedFiles]
    queue.push(...files.map((file) => ({ file, album: into })))
    pump()
  }

  function pump() {
    const current = session()
    if (!current) return
    while (active.value < CONCURRENCY && queue.length > 0) {
      active.value++
      void run(queue.shift()!, current).finally(() => {
        if (current.signal.aborted) return
        active.value--
        pump()
      })
    }
  }

  function bytes(files: File[]) {
    return files.reduce((sum, file) => sum + file.size, 0)
  }

  // A file stops counting as on its way and counts in full as ended,
  // whether it was uploaded or failed.
  function ended(uploads: Upload[]) {
    for (const u of uploads) {
      sending.value.delete(u)
    }
    endedBytes.value += bytes(uploads.map((u) => u.file))
  }

  async function run(upload: Upload, current: UploadSession) {
    const { signal } = current
    for (let attempt = 1; !signal.aborted; attempt++) {
      try {
        const result = await send(upload, current)
        if (signal.aborted) return
        usePhotosStore().merge([result.photo], upload.album?.id)
        if (upload.album) {
          landed.value = { album: upload.album.id }
        }
        if (result.restored) {
          restored.value++
        } else if (result.duplicate) {
          duplicates.value++
        }
        if (result.waiting) {
          waiting.value++
        }
        ended([upload])
        done.value++
        return
      } catch (error) {
        if (signal.aborted) return
        if (error instanceof SessionEndedError) {
          notifyUnauthorized()
          return
        }
        if (error instanceof AlbumGoneError) {
          // The files still waiting for that album would fail the same way.
          const gone = queue.filter((u) => u.album?.id === upload.album?.id)
          queue = queue.filter((u) => u.album?.id !== upload.album?.id)
          ended([upload, ...gone])
          failures.value = [...failures.value, ...[upload, ...gone].map((u) => ({ ...u, error: error.message }))]
          return
        }
        if (!(error instanceof RetryableError) || attempt >= MAX_ATTEMPTS) {
          const message = error instanceof Error ? error.message : t('uploads.failed')
          ended([upload])
          failures.value = [...failures.value, { ...upload, error: message }]
          return
        }
        await new Promise<void>((resolve) => {
          function finish() {
            clearTimeout(timer)
            signal.removeEventListener('abort', finish)
            resolve()
          }
          const timer = setTimeout(finish, RETRY_DELAY_MS * attempt)
          signal.addEventListener('abort', finish, { once: true })
        })
      }
    }
  }

  async function send(upload: Upload, { owner, signal }: UploadSession): Promise<UploadResult> {
    const { file, album } = upload
    const body = new FormData()
    body.append('file', file)

    // XMLHttpRequest rather than fetch, which reports no upload progress.
    sending.value.set(upload, 0)
    let response: Response
    try {
      const query = album ? `?album=${album.id}` : ''
      response = await post(`${API_BASE}/photos${query}`, body, owner, signal, (loaded) => {
        if (signal.aborted) return
        // The form adds a few hundred bytes around the file.
        sending.value.set(upload, Math.min(loaded, file.size))
      })
    } catch {
      throw new RetryableError(t('uploads.network'))
    } finally {
      // A retry starts from zero; a finished file counts through ended.
      if (!signal.aborted) sending.value.set(upload, 0)
    }
    if (response.ok) {
      return (await response.json()) as UploadResult
    }
    if (response.status === 401 || response.status === 409) {
      throw new SessionEndedError()
    }
    if (response.status === 404 && album) {
      throw new AlbumGoneError(t('uploads.albumGone', { album: album.name }))
    }
    const message = await errorMessage(response)
    // 507 is a full disk: trying again at once would send the file for nothing.
    throw response.status >= 500 && response.status !== 507 ? new RetryableError(message) : new Error(message)
  }

  function post(url: string, body: FormData, owner: number, signal: AbortSignal, onProgress: (loaded: number) => void) {
    return new Promise<Response>((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      xhr.open('POST', url)
      xhr.setRequestHeader(UPLOAD_OWNER_HEADER, String(owner))
      xhr.upload.onprogress = (event) => onProgress(event.loaded)
      xhr.onload = () => {
        try {
          resolve(new Response(xhr.responseText || null, { status: xhr.status }))
        } catch (error) {
          reject(error)
        }
      }
      xhr.onerror = () => reject(new Error('network'))
      xhr.onabort = () => reject(new Error('aborted'))
      const abort = () => xhr.abort()
      xhr.onloadend = () => signal.removeEventListener('abort', abort)
      signal.addEventListener('abort', abort, { once: true })
      try {
        xhr.send(body)
      } catch (error) {
        signal.removeEventListener('abort', abort)
        reject(error)
      }
    })
  }

  async function errorMessage(response: Response) {
    try {
      return apiError(((await response.json()) as { error: string }).error)
    } catch {
      return t('uploads.status', { status: response.status })
    }
  }

  function retryFailed() {
    const failed = failures.value
    failures.value = []
    total.value -= failed.length
    const failedBytes = bytes(failed.map((f) => f.file))
    totalBytes.value -= failedBytes
    endedBytes.value -= failedBytes
    // Files of different albums go back each with its own.
    const byAlbum = new Map<number | null, Upload[]>()
    for (const f of failed) {
      const key = f.album?.id ?? null
      byAlbum.set(key, [...(byAlbum.get(key) ?? []), f])
    }
    for (const group of byAlbum.values()) {
      add(
        group.map((u) => u.file),
        group[0]!.album,
      )
    }
  }

  function dismiss() {
    if (!running.value) {
      total.value = 0
      failures.value = []
    }
  }

  return {
    total,
    done,
    duplicates,
    restored,
    waiting,
    skipped,
    failures,
    running,
    visible,
    progress,
    sentBytes,
    totalBytes,
    album,
    landed,
    dialogOpen,
    dialogAlbum,
    leaving,
    openDialog,
    session,
    add,
    retryFailed,
    dismiss,
  }
})
