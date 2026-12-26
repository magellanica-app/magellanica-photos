// Run from frontend with node --test tests/uploads.test.mjs.
import assert from 'node:assert/strict'
import { setImmediate } from 'node:timers/promises'
import { test } from 'node:test'
import { createPinia, setActivePinia } from 'pinia'
import { createServer } from 'vite'

test('changing accounts releases upload state and ignores late callbacks', async (t) => {
  const vite = await createServer({ configFile: false, server: { middlewareMode: true, hmr: false }, appType: 'custom' })
  t.after(() => vite.close())
  const { useAuthStore } = await vite.ssrLoadModule('/src/stores/auth.ts')
  const { useUploadsStore } = await vite.ssrLoadModule('/src/stores/uploads.ts')
  const { setUnauthorizedHandler } = await vite.ssrLoadModule('/src/api/client.ts')
  const originalDocument = globalThis.document
  globalThis.document = { documentElement: {} }
  t.after(() => { globalThis.document = originalDocument })
  setActivePinia(createPinia())

  const requests = []
  const originalXHR = globalThis.XMLHttpRequest
  globalThis.XMLHttpRequest = class {
    upload = {}
    open() {}
    setRequestHeader(name, value) {
      assert.equal(name, 'X-Upload-Owner')
      this.owner = value
    }
    send() { requests.push(this) }
    abort() {
      this.aborted = true
      this.onabort()
      this.onloadend()
    }
    respond(status, body) {
      this.status = status
      this.responseText = JSON.stringify(body)
      this.onload()
      this.onloadend()
    }
  }
  t.after(() => { globalThis.XMLHttpRequest = originalXHR })
  const auth = useAuthStore()
  const uploads = useUploadsStore()
  let unauthorized = 0
  setUnauthorizedHandler(() => {
    unauthorized++
    auth.clear()
  })

  auth.user = { id: 1 }
  const session = uploads.session()
  const files = Array.from({ length: 5 }, (_, i) => new File(['image'], `original-${i}.jpg`))
  uploads.add(files, { id: 10, name: 'Original album' }, ['skipped.txt'])
  uploads.openDialog({ id: 10, name: 'Original album' })
  assert.equal(requests.length, 3)
  requests[0].respond(400, { error: 'Bad file' })
  await setImmediate()
  assert.equal(uploads.failures.length, 1)
  assert.equal(requests.length, 4)

  // Resolve responses before clearing auth, leaving their continuations pending.
  requests[1].respond(401, { error: 'Session ended' })
  requests[2].respond(201, { photo: { id: 12, hiddenUnder: null, status: 'pending' } })
  auth.clear()
  assert.equal(session.signal.aborted, true)
  assert.equal(requests[3].aborted, true)
  assert.equal(uploads.visible, false)
  assert.equal(uploads.running, false)
  assert.equal(uploads.dialogOpen, false)
  assert.equal(uploads.album, null)
  assert.deepEqual(uploads.failures, [])
  assert.deepEqual(uploads.skipped, [])

  auth.user = { id: 2 }
  uploads.retryFailed()
  uploads.add([new File(['image'], 'new.jpg')])
  requests[3].upload.onprogress({ loaded: 5 })
  await setImmediate()
  assert.equal(unauthorized, 0)
  assert.deepEqual(requests.map((request) => request.owner), ['1', '1', '1', '1', '2'])
  assert.equal(uploads.running, true)
  assert.equal(uploads.total, 1)
  assert.equal(uploads.sentBytes, 0)
  assert.equal(uploads.done, 0)
  assert.equal(uploads.landed, null)

  const secondSession = uploads.session()
  auth.user = { id: 1 }
  assert.equal(secondSession.signal.aborted, true)
  assert.notEqual(uploads.session().signal, session.signal)
  assert.equal(uploads.running, false)
})
