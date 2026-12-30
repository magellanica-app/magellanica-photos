// The main path through the application in a real browser. It runs against the
// stack that `make e2e` starts. Steps build on each other, so the first failure ends the run.
import { execFileSync } from 'node:child_process'
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { chromium } from 'playwright-core'

const BASE = process.env.E2E_BASE_URL ?? 'http://127.0.0.1:18080'
const PASSWORD = process.env.E2E_PASSWORD
const here = dirname(fileURLToPath(import.meta.url))
const FIXTURES = join(here, '../../backend/internal/media/testdata')
const RESULTS = join(here, 'results')
const TILE_HOST = 'https://tile.openstreetmap.org/'
const PHOTOS = ['landscape.jpg', 'landscape.png', 'landscape.webp', 'landscape.heic', 'rotated.jpg'].map((f) => join(FIXTURES, f))

mkdirSync(RESULTS, { recursive: true })

const browser = await chromium.launch({ channel: 'chrome', headless: !process.env.E2E_HEADED })
// The date fields take dates the way the browser's language writes them, so the language is fixed.
const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, locale: 'en-US' })

const problems = []
let loggedIn = false
// A step that makes the server refuse on purpose says so, so that its answers are not problems.
let expectedRefusal = false

// What the Content-Security-Policy blocks is never sent and throws nothing, and a worker of the map
// that does not load fails as quietly: only the console tells.
function watchConsole(p) {
  p.on('console', (message) => {
    if (message.text().includes('Content Security Policy')) {
      problems.push(`blocked by the policy: ${message.text()}`)
    }
    if (message.text().includes('Worker failed to load')) {
      problems.push(`the map's worker: ${message.text()}`)
    }
  })
}

page.on('pageerror', (error) => problems.push(`page error: ${error.message}`))
watchConsole(page)
page.on('response', (response) => {
  // Before logging in, the application asks who the user is and gets a 401.
  if (response.status() >= 400 && loggedIn && !expectedRefusal) {
    problems.push(`${response.status()} ${response.request().method()} ${response.url()}`)
  }
})

const tile = (n) => page.getByTestId('tile').nth(n)
const button = (name) => page.getByRole('button', { name, exact: true })
const dialog = () => page.getByRole('dialog')

function waitFor(what, predicate, arg) {
  return page.waitForFunction(predicate, arg, { timeout: 30_000 }).catch(() => {
    throw new Error(`timed out waiting for ${what}`)
  })
}

const tiles = (n) =>
  waitFor(`${n} tiles`, (k) => document.querySelectorAll('[data-testid=tile]').length === k, n)

const previews = (n) =>
  waitFor(`${n} previews`, (k) => document.querySelectorAll('[data-testid=tile] img').length === k, n)

// Does something and waits for the request it must cause. Notices do not prove
// this: one from the previous step may still be on the screen.
async function expectRequest(path, action) {
  await Promise.all([
    page.waitForResponse((r) => r.request().method() !== 'GET' && new URL(r.url()).pathname.endsWith(path) && r.ok(), { timeout: 30_000 }),
    action(),
  ])
}

// Types a day, given as YYYY-MM-DD, into a date field the way en-US writes it.
async function typeDate(label, day) {
  const [year, month, date] = day.split('-')
  const field = page.getByLabel(label, { exact: true })
  await field.fill(`${month}/${date}/${year}`)
  await field.press('Enter')
}

// All filters of the timeline but the file name are in a panel.
const openFilters = () => page.getByRole('button', { name: /^Filters/ }).click()
// The rarer actions of the viewer are items of its "⋮" menu.
const viewerMenu = async (key) => {
  await page.getByTestId('viewer-more').click()
  await page.getByTestId(key).click()
}
const closeFilters = () => closeWithEscape(page.locator('.filter-menu'))

async function select(n) {
  await tile(n).hover()
  await page.getByTestId('tile-check').nth(n).click()
}

// An action of the selection bar, which is in a menu when the buttons do not fit.
async function selectionAction(name, on = page) {
  const menu = on.getByRole('button', { name: 'Actions on the selection', exact: true })
  await on.getByText(/^\d+ selected$/).waitFor()
  if (await menu.isVisible()) {
    await menu.click()
    await on.locator('.v-list-item', { hasText: name }).click()
  } else {
    await on.getByRole('button', { name, exact: true }).click()
  }
}

async function addTag(name) {
  await button('Tags').click()
  await page.getByLabel('Add tags').fill(name)
  await page.keyboard.press('Enter')
  await expectRequest('/photos/tags', () => button('Save').click())
  await button('Save').waitFor({ state: 'hidden' })
}

// A dialog ignores keys during its opening animation, so this keeps trying.
async function closeWithEscape(content) {
  await content.waitFor()
  for (let attempt = 0; attempt < 20; attempt++) {
    await page.keyboard.press('Escape')
    const closed = await content.waitFor({ state: 'hidden', timeout: 250 }).then(() => true, () => false)
    if (closed) {
      return
    }
  }
  throw new Error('Escape did not close the dialog')
}

async function shareWithGuest() {
  await page.getByLabel('Share with').click()
  await page.getByRole('option', { name: 'guest' }).click()
  // The list of logins covers the dialog's lower part until a click elsewhere closes it.
  await dialog().getByText(/^Share this/).click()
  await expectRequest('/sharing', () => button('Save').click())
  await button('Save').waitFor({ state: 'hidden' })
}

// Chooses files through the upload dialog, which must be open.
async function chooseFiles(files, kind = 'Choose files') {
  const [chooser] = await Promise.all([page.waitForEvent('filechooser'), button(kind).click()])
  await chooser.setFiles(files)
}

async function moveToTrash() {
  await expectRequest('/photos/trash', () => button('Move to trash').click())
}

async function apiTotal(path) {
  const response = await page.request.get(`${BASE}/api/v1/${path}`)
  return (await response.json()).items.length
}

const steps = {
  'log in': async () => {
    await page.goto(BASE)
    await page.getByLabel('Login').fill('admin')
    await page.getByLabel('Password').fill(PASSWORD)
    await page.keyboard.press('Enter')
    await button('Upload').waitFor()
    loggedIn = true
  },
  'an administrator keeps the media processes warm': async () => {
    await page.goto(`${BASE}/admin#admin-media`)
    const warm = page.getByTestId('warm-media').getByRole('checkbox')
    await warm.waitFor()
    // Off by default. Without the media service there is nothing to switch.
    if (await warm.isChecked()) {
      throw new Error('the warm processes are on before an administrator asks for them')
    }
    // E2E_MEDIA_WARM= leaves them off.
    if (process.env.E2E_MEDIA_WARM !== '' && (await warm.isEnabled())) {
      await warm.check()
      await expectRequest('/settings/media', () => button('Save').click())
      await button('Save').waitFor({ state: 'hidden' })
      await page.reload()
      await waitFor('the saved switch', () => document.querySelector('[data-testid=warm-media] input')?.checked)
    }
    // The rest of the test then reads its files with them.
    await page.goto(BASE)
    await button('Upload').waitFor()
  },
  'an administrator sees the free space and changes the reserve': async () => {
    await page.goto(`${BASE}/admin#admin-storage`)
    await page.getByTestId('volume').first().waitFor()
    if (process.env.E2E_SHOT) await page.screenshot({ path: process.env.E2E_SHOT, fullPage: true })
    const reserve = page.getByTestId('disk-reserve').locator('input')
    for (const gigabytes of ['2', '1']) {
      await reserve.fill(gigabytes)
      await expectRequest('/settings/storage', () => button('Save').click())
      await button('Save').waitFor({ state: 'hidden' })
      await page.reload()
      await page.getByTestId('volume').first().waitFor()
      if ((await reserve.inputValue()) !== gigabytes) {
        throw new Error('the reserve was not saved')
      }
    }
    await page.goto(BASE)
    await button('Upload').waitFor()
  },
  'upload photos and get previews': async () => {
    await button('Upload').click()
    await chooseFiles(PHOTOS)
    await previews(5)
    // The timeline groups photos by month, after reading the dates from EXIF.
    await page.getByTestId('month').first().waitFor()
  },
  'the timeline scrolls in a short window': async () => {
    await page.setViewportSize({ width: 1280, height: 360 })
    try {
      await tile(0).hover()
      await page.mouse.wheel(0, 400)
      await waitFor('the grid to scroll', () => document.querySelector('[data-testid=grid-scroller]').scrollTop > 0)
      await page.mouse.wheel(0, -400)
    } finally {
      await page.setViewportSize({ width: 1280, height: 800 })
    }
  },
  'show the timeline as a list, which this browser remembers': async () => {
    await button('List').click()
    await page.getByRole('columnheader', { name: 'Date taken' }).first().waitFor()
    await previews(5)
    await page.reload()
    await page.getByRole('columnheader', { name: 'Date taken' }).first().waitFor()
    await page.screenshot({ path: join(RESULTS, 'list.png') })
    await button('Grid').click()
    await waitFor('the grid again', () => !document.querySelector('[role=columnheader]'))
    await previews(5)
  },
  'order by date added and find by file name': async () => {
    await button('Order').click()
    await page.locator('.v-list-item', { hasText: 'Date added' }).click()
    await waitFor('one month, that of the upload', () => document.querySelectorAll('[data-testid=month]').length === 1)
    await page.getByRole('textbox', { name: 'File name' }).fill('rotated')
    await waitFor('only the named photo', () => document.querySelectorAll('[data-testid=tile-check]').length === 1)
    await page.goto(`${BASE}/`)
    await previews(5)
  },
  'select a range': async () => {
    const top = async () => (await page.getByTestId('tile-check').first().boundingBox()).y
    const before = await top()
    await select(0)
    const after = await top()
    if (after !== before) throw new Error(`selecting moved the photos from ${before} to ${after}`)
    await page.getByTestId('tile-check').nth(2).click({ modifiers: ['Shift'] })
    await page.getByText('3 selected').waitFor()
  },
  'add the selection to a new album': async () => {
    await button('Add to album').click()
    await page.getByLabel('New album').fill('Trip')
    await expectRequest('/photos', () => button('Create').click())
    await page.getByText('3 selected').waitFor({ state: 'hidden' })
  },
  'add the open photo to an album from the viewer': async () => {
    await page.getByTestId('tile-open').first().click()
    const viewer = page.getByTestId('viewer')
    await viewer.waitFor()
    // The dialog marks the album the photo is in already.
    await viewerMenu('viewer-album-button')
    await page.locator('.v-list-item', { hasText: 'Trip' }).getByText('Already in this album').waitFor()
    await page.getByLabel('New album').fill('Solo')
    await expectRequest('/photos', () => button('Create').click())
    await page.getByText('1 photo added to Solo').waitFor()
    // The details list both albums, and take the photo out of one.
    const listed = page.getByTestId('viewer-albums')
    if ((await listed.count()) === 0) {
      await page.getByTestId('viewer-info').click()
    }
    await listed.getByText('Trip').waitFor()
    await expectRequest('/photos/remove', () => listed.getByRole('button', { name: 'Remove Solo' }).click())
    await listed.getByText('Solo').waitFor({ state: 'detached' })
    // Out of the way of the later steps.
    const albums = await (await page.request.get(`${BASE}/api/v1/albums`)).json()
    const solo = albums.find((album) => album.name === 'Solo')
    if (solo?.photoCount !== 0) {
      throw new Error('the photo did not leave the new album')
    }
    await page.request.delete(`${BASE}/api/v1/albums/${solo.id}`)
    // The viewer stayed open, and an album in the details leads to its page.
    await viewer.waitFor()
    await listed.getByText('Trip').click()
    await page.waitForURL(/\/albums\/\d+$/)
    await viewer.waitFor({ state: 'detached' })
    await tiles(3)
    await page.goto(BASE)
    await previews(5)
  },
  'tag photos': async () => {
    await select(0)
    await select(1)
    await addTag('Sea')
    await select(4)
    await addTag('City')
  },
  'filter by one tag from the tags page': async () => {
    await page.goto(`${BASE}/tags`)
    await page.getByRole('link', { name: 'Sea', exact: true }).click()
    await tiles(2)
  },
  'a second tag widens the search': async () => {
    await openFilters()
    await page.getByRole('combobox', { name: 'Any of these tags' }).click()
    await page.getByRole('option', { name: 'City' }).click()
    await page.keyboard.press('Escape')
    await closeFilters()
    await tiles(3)
    // The chosen tags show as chips under the toolbar, and removing one narrows the search again.
    await button('Remove City').click()
    await tiles(2)
  },
  'filter by date': async () => {
    await openFilters()
    await typeDate('From', '2000-01-01')
    await typeDate('To', '2000-01-02')
    await closeFilters()
    await page.getByText('No photos match these filters').waitFor()
    // The empty state offers the same way out as the chips above it.
    await page.getByTestId('empty-state').getByRole('button', { name: 'Clear all filters' }).click()
    await tiles(5)
  },
  'filter by camera': async () => {
    await openFilters()
    await page.getByRole('combobox', { name: 'Any of these cameras' }).click()
    await page.getByRole('option', { name: /Canon EOS R5/ }).click()
    await page.keyboard.press('Escape')
    await tiles(1)
    // The other filters leave the chosen camera no photos, and it stays in its list to be removed.
    await typeDate('From', '2000-01-01')
    await typeDate('To', '2000-01-02')
    await page.getByRole('combobox', { name: 'Any of these cameras' }).click()
    await page.getByRole('option', { name: /Canon EOS R5.*0 photos/ }).waitFor()
    await page.keyboard.press('Escape')
    await closeFilters()
    await page.getByTestId('applied-filters').getByRole('button', { name: 'Clear all filters' }).click()
    await tiles(5)
  },
  'the viewer goes full screen and leaves it when closed': async () => {
    const full = (expected) => page.waitForFunction((value) => (document.fullscreenElement !== null) === value, expected)
    await page.getByTestId('tile-open').first().click()
    await viewerMenu('viewer-fullscreen')
    await full(true)
    // Escape leaves full screen first and keeps the viewer open.
    await page.keyboard.press('Escape')
    await full(false)
    await page.getByTestId('viewer').waitFor()
    await page.keyboard.press('f')
    await full(true)
    await page.getByTestId('viewer').getByRole('button', { name: 'Close', exact: true }).click()
    await page.getByTestId('viewer').waitFor({ state: 'detached' })
    await full(false)
  },
  'without the ML service, search says so and similar photos open from the viewer': async () => {
    await page.goto(`${BASE}/search`)
    await page.getByText('Search by description is unavailable').waitFor()
    if (await page.getByLabel('Search by description').isEnabled()) {
      throw new Error('the search field is enabled without the ML service')
    }
    await page.goto(BASE)
    await page.getByTestId('tile-open').first().click()
    await page.getByTestId('viewer').waitFor()
    await viewerMenu('viewer-similar-button')
    await page.waitForURL(/\/search\?similar=\d+$/)
    await page.getByText('No similar photos yet').waitFor()
  },
  'open the album and choose a cover': async () => {
    await page.goto(`${BASE}/albums`)
    await page.getByText('Trip').click()
    await tiles(3)
    await select(2)
    await expectRequest('/cover', () => selectionAction('Set as cover'))
  },
  'take the open photo out of the album on the page and stay on it': async () => {
    const album = Number(page.url().split('/').pop())
    const held = await (await page.request.get(`${BASE}/api/v1/photos?album=${album}`)).json()
    const viewer = page.getByTestId('viewer')
    const panel = page.getByTestId('viewer-albums')
    const takeOut = () => expectRequest('/photos/remove', () => panel.getByRole('button', { name: 'Remove Trip' }).click())
    await page.getByTestId('tile-open').first().click()
    await viewer.waitFor()
    const name = await viewer.getAttribute('aria-label')
    await takeOut()
    await panel.getByText('Trip').waitFor({ state: 'detached' })
    if ((await viewer.getAttribute('aria-label')) !== name) {
      throw new Error('the viewer left the photo taken out of the album')
    }
    // Put back, it stays in the grid.
    await page.getByTestId('viewer-add-album').click()
    await expectRequest('/photos', () => page.locator('.v-dialog .v-list-item', { hasText: 'Trip' }).click())
    await panel.getByText('Trip').waitFor()
    await closeWithEscape(viewer)
    await tiles(3)
    // Taken out, it still has its neighbour, and leaves the grid as the viewer closes.
    await page.getByTestId('tile-open').first().click()
    await takeOut()
    await panel.getByText('Trip').waitFor({ state: 'detached' })
    await page.keyboard.press('ArrowRight')
    await waitFor('the next photo', (before) => document.querySelector('[data-testid=viewer]')?.ariaLabel !== before, name)
    await closeWithEscape(viewer)
    await tiles(2)
    const back = await page.request.post(`${BASE}/api/v1/albums/${album}/photos`, { data: { ids: held.items.map((photo) => photo.id) } })
    if (!back.ok()) {
      throw new Error(`putting the photo back answered ${back.status()}`)
    }
    await page.reload()
    await previews(3)
  },
  'remove a photo from the album': async () => {
    await select(0)
    await expectRequest('/photos/remove', () => selectionAction('Remove from album'))
    await tiles(2)
  },
  'share an album and a photo with a second user': async () => {
    const created = await page.request.post(`${BASE}/api/v1/users`, { data: { login: 'guest', password: PASSWORD, role: 'user' } })
    if (!created.ok()) {
      throw new Error(`creating the second user answered ${created.status()}`)
    }
    await button('Album actions').click()
    await page.locator('.v-list-item', { hasText: /^Share$/ }).click()
    await shareWithGuest()

    await page.goto(BASE)
    await previews(5)
    await select(4)
    await button('Share').click()
    await shareWithGuest()
    await page.getByText('1 selected').waitFor({ state: 'hidden' })
  },
  'the second user sees them, read-only': async () => {
    const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, locale: 'en-US' })
    const guest = await context.newPage()
    watchConsole(guest)
    guest.on('pageerror', (error) => problems.push(`second user's page error: ${error.message}`))
    await guest.goto(BASE)
    await guest.getByLabel('Login').fill('guest')
    await guest.getByLabel('Password').fill(PASSWORD)
    await guest.keyboard.press('Enter')
    await guest.getByRole('button', { name: 'Upload', exact: true }).waitFor()

    const guestTiles = (n) =>
      guest.waitForFunction((k) => document.querySelectorAll('[data-testid=tile] img').length === k, n, { timeout: 30_000 }).catch(() => {
        throw new Error(`timed out waiting for the second user to see ${n} photos`)
      })

    // The timeline shows what was shared next to the user's own photos, which the guest has none of.
    await guestTiles(3)
    if ((await guest.getByTestId('tile-check').count()) > 0) {
      throw new Error('another user\'s photos can be selected in the timeline')
    }
    await guest.getByRole('button', { name: 'Mine', exact: true }).click()
    await guest.getByText('No photos yet').waitFor()
    await guest.getByRole('button', { name: 'All', exact: true }).click()
    await guestTiles(3)

    // Their marks tell them apart from the guest's own.
    await guest.getByTestId('tile-shared').first().waitFor()

    // The albums page shows the shared album next to the guest's own, unless set to Mine.
    await guest.goto(`${BASE}/albums`)
    await guest.getByRole('button', { name: 'Mine', exact: true }).click()
    await guest.getByText('No albums yet').waitFor()
    await guest.getByRole('button', { name: 'All', exact: true }).click()
    const trip = guest.locator('.v-card-title', { hasText: 'Trip' })
    await trip.click()
    await guestTiles(2)
    if ((await guest.getByTestId('tile-check').count()) > 0) {
      throw new Error('another user\'s photos can be selected')
    }
    await guest.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Albums', exact: true }).click()
    await guest.waitForURL(/\/albums$/)
    await trip.waitFor()

    await guest.goto(BASE)
    await guestTiles(3)
    await guest.getByTestId('tile-open').first().click()
    await guest.getByTestId('viewer').waitFor()
    if ((await guest.getByRole('button', { name: 'Move to trash', exact: true }).count()) > 0) {
      throw new Error('another user\'s photo offers to be moved to the trash')
    }
    // Only the owner has the original: others download the preview, without location and camera data.
    const download = guest.getByTestId('viewer-download')
    const href = await download.getAttribute('href')
    if (!href?.endsWith('variant=preview')) {
      throw new Error(`another user's photo downloads ${href}`)
    }
    const original = await guest.request.get(new URL(href.replace('variant=preview', 'variant=original'), BASE).href)
    if (original.status() !== 403) {
      throw new Error(`another user's original answers ${original.status()}`)
    }
    await context.close()
  },
  'a public link opens an album for a visitor with no account, until it is revoked': async () => {
    await page.goto(`${BASE}/albums`)
    await page.getByText('Trip').click()
    await tiles(2)
    await button('Album actions').click()
    await page.locator('.v-list-item', { hasText: /^Public links$/ }).click()
    await page.getByTestId('create-album-link').click()
    const link = page.getByTestId('album-link')
    await link.waitFor()
    const address = await link.locator('input').inputValue()
    if (!address.includes('/s/')) {
      throw new Error(`the public address is ${address}`)
    }

    const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, locale: 'en-US' })
    const visitor = await context.newPage()
    watchConsole(visitor)
    visitor.on('pageerror', (error) => problems.push(`visitor's page error: ${error.message}`))
    await visitor.goto(address)
    await visitor.getByRole('heading', { name: 'Trip' }).waitFor()
    await visitor
      .waitForFunction(
        () => {
          const images = [...document.querySelectorAll('[data-testid=public-photo] img')]
          return images.length === 2 && images.every((img) => img.complete && img.naturalWidth > 0)
        },
        undefined,
        { timeout: 30_000 },
      )
      .catch(() => {
        throw new Error('the visitor did not see the two previews')
      })
    if ((await visitor.getByRole('button', { name: 'Upload', exact: true }).count()) > 0) {
      throw new Error('a visitor sees the application')
    }
    await visitor.getByTestId('public-photo').first().click()
    await visitor.getByTestId('public-viewer').waitFor()
    await visitor.keyboard.press('Escape')
    await visitor.getByTestId('public-viewer').waitFor({ state: 'hidden' })

    // Revoking asks to confirm, then closes the link at once.
    await dialog().getByRole('button', { name: 'Revoke', exact: true }).click()
    await Promise.all([
      page.waitForResponse((r) => r.request().method() === 'DELETE' && /\/links\/\d+$/.test(new URL(r.url()).pathname) && r.ok(), { timeout: 30_000 }),
      page.getByRole('dialog').last().getByRole('button', { name: 'Revoke', exact: true }).click(),
    ])
    await visitor.reload()
    await visitor.getByTestId('public-missing').waitFor()
    await context.close()
    await dialog().getByRole('button', { name: 'Close', exact: true }).click()
  },
  'a user given the right adds a photo to another user\'s album and takes it out': async () => {
    await page.goto(`${BASE}/albums`)
    await page.getByText('Trip').click()
    await tiles(2)
    const toggleRight = async () => {
      await button('Album actions').click()
      await page.locator('.v-list-item', { hasText: /^Share$/ }).click()
      await dialog().getByLabel('Can add photos', { exact: true }).click()
      await page.locator('.v-overlay--active .v-list-item', { hasText: /^guest$/ }).click()
      await page.keyboard.press('Escape')
      await expectRequest('/sharing', () => button('Save').click())
      await button('Save').waitFor({ state: 'hidden' })
    }
    await toggleRight()
    await page.getByTestId('album-notice').waitFor()

    const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, locale: 'en-US' })
    const guest = await context.newPage()
    watchConsole(guest)
    guest.on('pageerror', (error) => problems.push(`contributor's page error: ${error.message}`))
    await guest.goto(BASE)
    await guest.getByLabel('Login').fill('guest')
    await guest.getByLabel('Password').fill(PASSWORD)
    await guest.keyboard.press('Enter')
    await guest.getByRole('button', { name: 'Upload', exact: true }).waitFor()
    const guestTiles = (n) =>
      guest.waitForFunction((k) => document.querySelectorAll('[data-testid=tile] img').length === k, n, { timeout: 30_000 }).catch(() => {
        throw new Error(`timed out waiting for the contributor to see ${n} photos`)
      })

    await guest.goto(`${BASE}/albums`)
    await guest.locator('.v-card-title', { hasText: 'Trip' }).click()
    await guestTiles(2)
    await guest.getByTestId('album-notice').getByText('without location and camera data').waitFor()
    const clipped = await guest.getByTestId('album-notice').evaluate((notice) => notice.scrollHeight > notice.clientHeight + 1)
    if (clipped) {
      throw new Error('the album notice is cut off')
    }
    await guest.getByRole('button', { name: 'Album actions', exact: true }).click()
    await guest.locator('.v-list-item', { hasText: /^Upload to album$/ }).click()
    const [chooser] = await Promise.all([guest.waitForEvent('filechooser'), guest.getByRole('button', { name: 'Choose files', exact: true }).click()])
    // A file of its own: purged below, its content must not be one a later step imports.
    const added = join(mkdtempSync(join(tmpdir(), 'e2e-contributor-')), 'added.png')
    writeFileSync(added, Buffer.concat([readFileSync(PHOTOS[1]), Buffer.from('contributor')]))
    await chooser.setFiles(added)
    await guestTiles(3)

    // The owner sees the added photo, can select it to remove it, and can make it the cover from the viewer.
    await page.reload()
    await previews(3)
    if ((await page.getByTestId('tile-check').count()) !== 3) {
      throw new Error('the owner cannot select another user\'s photo')
    }

    const addedTile = page.getByTestId('tile').filter({ has: page.getByTestId('tile-shared') })
    await addedTile.getByTestId('tile-open').click()
    await page.getByTestId('viewer').waitFor()
    await expectRequest('/cover', () => viewerMenu('viewer-cover-button'))
    await closeWithEscape(page.getByTestId('viewer'))

    // Only the contributor's own photo can be selected, and it leaves the album.
    if ((await guest.getByTestId('tile-check').count()) !== 1) {
      throw new Error('the contributor can select other users\' photos')
    }
    const own = guest.getByTestId('tile').filter({ has: guest.getByTestId('tile-check') })
    await own.hover()
    await guest.getByTestId('tile-check').click()
    await selectionAction('Remove from album', guest)
    await guestTiles(2)

    // Out of the way of the later steps.
    const mine = await (await guest.request.get(`${BASE}/api/v1/photos`)).json()
    const ids = mine.items.map((photo) => photo.id)
    for (const path of ['photos/trash', 'photos/purge']) {
      const response = await guest.request.post(`${BASE}/api/v1/${path}`, { data: { ids } })
      if (!response.ok()) {
        throw new Error(`${path} answered ${response.status()}`)
      }
    }
    await context.close()
    await page.reload()
    await tiles(2)
    await toggleRight()
    await page.getByTestId('album-notice').waitFor({ state: 'hidden' })
  },
  'upload into a new album from the dialog, then into it from the album menu': async () => {
    await page.goto(BASE)
    await previews(5)
    await button('Upload').click()
    await dialog().getByLabel('Album').fill('Holiday')
    await chooseFiles(PHOTOS.slice(0, 2))
    await page.getByText('Into Holiday').waitFor({ timeout: 30_000 })
    await page.goto(`${BASE}/albums`)
    await page.getByText('Holiday').click()
    await tiles(2)
    await button('Album actions').click()
    await page.locator('.v-list-item', { hasText: /^Upload to album$/ }).click()
    await chooseFiles(PHOTOS.slice(2, 3))
    // The photo joins the open album, and its count follows, with no reload.
    await tiles(3)
    await page.getByText('3 photos').waitFor()
  },
  'upload a folder with its subfolders, skipping files that are not photos and ignoring hidden ones': async () => {
    const folder = mkdtempSync(join(tmpdir(), 'magellanica-folder-'))
    mkdirSync(join(folder, 'nested'))
    copyFileSync(PHOTOS[0], join(folder, 'one.jpg'))
    copyFileSync(PHOTOS[1], join(folder, 'nested', 'TWO.PNG'))
    writeFileSync(join(folder, 'notes.txt'), 'not a photo')
    // macOS metadata next to a photo is ignored, not reported as skipped.
    writeFileSync(join(folder, '._one.jpg'), 'AppleDouble')
    writeFileSync(join(folder, 'nested', 'IMG_1.jpg.supplemental-metadata.json'), '{}')
    await page.goto(BASE)
    await previews(5)
    await button('Upload').click()
    await chooseFiles(folder, 'Choose folder')
    await page.getByText('Uploaded 2 of 2').waitFor({ timeout: 30_000 })
    await page.getByText('2 files skipped: not photos or videos.').waitFor()
    await page.getByText('Show', { exact: true }).click()
    await page.getByText(/nested\/IMG_1\.jpg\.supplemental-metadata\.json$/).waitFor()
  },
  'an administrator sees the photos of all users': async () => {
    await page.goto(`${BASE}/all`)
    await previews(5)
  },
  'mark a favorite in the viewer and take it off on the Favorites page': async () => {
    await page.goto(BASE)
    await previews(5)
    await page.getByTestId('tile-open').first().click()
    await expectRequest('/photos/favorites', () => button('Add to favorites').click())
    await button('Remove from favorites').waitFor()
    await page.keyboard.press('Escape')
    await page.goto(`${BASE}/favorites`)
    await tiles(1)
    await select(0)
    await expectRequest('/photos/favorites', () => button('Remove from favorites').click())
    await page.getByTestId('empty-state').waitFor()
  },
  'archive a photo out of the timeline and take it back on the Archive page': async () => {
    await page.goto(BASE)
    await previews(5)
    await select(0)
    await expectRequest('/photos/archive', () => button('Archive').click())
    await tiles(4)
    await page.goto(`${BASE}/archive`)
    await tiles(1)
    await select(0)
    await expectRequest('/photos/archive', () => button('Take out of the archive').click())
    await page.getByTestId('empty-state').waitFor()
  },
  'trash a photo from the viewer and stay in the viewer': async () => {
    await page.goto(BASE)
    await previews(5)
    await page.getByTestId('tile-open').first().click()
    const viewer = page.getByTestId('viewer')
    await viewer.waitFor()

    // A swipe to the left shows the next photo, one to the right the previous.
    const swipe = (dx) =>
      page.getByTestId('viewer-image').evaluate((image, dx) => {
        const at = (type, x) =>
          image.dispatchEvent(new PointerEvent(type, { bubbles: true, pointerId: 7, pointerType: 'touch', isPrimary: true, clientX: x, clientY: 400 }))
        at('pointerdown', 640)
        at('pointermove', 640 + dx / 2)
        at('pointerup', 640 + dx)
      }, dx)
    const first = await viewer.getAttribute('aria-label')
    await swipe(-200)
    await waitFor('the next photo', (name) => document.querySelector('[data-testid=viewer]')?.ariaLabel !== name, first)
    await swipe(200)
    await waitFor('the first photo again', (name) => document.querySelector('[data-testid=viewer]')?.ariaLabel === name, first)

    // Escape closes a dialog over the viewer, not the viewer itself.
    await button('Tags').click()
    await closeWithEscape(page.getByLabel('Add tags'))
    if (!(await viewer.isVisible())) {
      throw new Error('Escape closed the viewer behind the dialog')
    }

    await moveToTrash()
    await viewer.waitFor()
    await page.keyboard.press('Escape')
    await tiles(4)
  },
  'restore from the trash': async () => {
    await page.goto(`${BASE}/trash`)
    await tiles(1)
    await select(0)
    await expectRequest('/photos/restore', () => button('Restore').click())
    await tiles(0)
  },
  'uploading a trashed photo restores it': async () => {
    await page.goto(BASE)
    await previews(5)
    await select(0)
    await moveToTrash()
    await tiles(4)
    await page.getByTestId('upload-files').setInputFiles(PHOTOS)
    await page.getByText('1 restored from the trash').waitFor({ timeout: 30_000 })
    await tiles(5)
  },
  'delete a photo permanently': async () => {
    await select(0)
    await moveToTrash()
    await page.goto(`${BASE}/trash`)
    await tiles(1)
    await select(0)
    await button('Delete').click()
    await expectRequest('/photos/purge', () => dialog().getByRole('button', { name: 'Delete' }).click())
    await page.getByText('The trash is empty').first().waitFor()
  },
  'empty the trash': async () => {
    await page.goto(BASE)
    await previews(4)
    await select(0)
    await moveToTrash()
    await page.goto(`${BASE}/trash`)
    await tiles(1)
    await button('Empty trash').click()
    await expectRequest('/photos/purge', () => dialog().getByRole('button', { name: 'Empty trash' }).click())
    await page.getByText('The trash is empty').first().waitFor()
  },
  'an administrator sees the job queue and changes the preview settings': async () => {
    await page.goto(`${BASE}/admin#admin-queue`)
    // The uploads so far were processed, and the queue streams in over SSE.
    await page.getByTestId('queue').getByRole('cell', { name: 'Photo processing', exact: true }).waitFor()
    await page.getByRole('link', { name: 'Previews', exact: true }).click()
    await page.getByLabel('Grid preview size').fill('300')
    await page.getByRole('link', { name: 'Videos', exact: true }).click()
    await dialog().getByRole('button', { name: 'Stay' }).click()
    await dialog().waitFor({ state: 'hidden' })
    await expectRequest('/settings/previews', () => button('Save').click())
    await button('Save').waitFor({ state: 'hidden' })
    await page.reload()
    await waitFor('the saved size', () => document.querySelector('[data-testid=grid-edge] input')?.value === '300')
  },
  'an administrator opens the activity journal': async () => {
    await page.goto(`${BASE}/logs`)
    await page.getByTestId('activity-events').getByText('Public link created').first().waitFor()
  },
  'an administrator imports a folder for the second user, twice': async () => {
    const scanFolder = async (runs, column, count) => {
      await expectRequest('/imports', () => button('Start scan').click())
      // The newest run comes first, once the list has reloaded.
      await waitFor(`${runs} scans`, (k) => document.querySelectorAll('[data-testid=import-run]').length === k, runs)
      const run = page.getByTestId('import-run').first()
      await run.getByText('Finished').waitFor({ timeout: 60_000 })
      const got = await run.getByTestId(column).textContent()
      if (got.trim() !== String(count)) {
        throw new Error(`${column} = ${got}, want ${count}`)
      }
    }
    await page.goto(`${BASE}/import`)
    await page.getByLabel('Owner').click()
    await page.getByRole('option', { name: 'guest' }).click()
    // The fixtures hold five photos, two DNG RAWs and nine videos more than the upload uses.
    await scanFolder(1, 'added', PHOTOS.length + 16)
    await scanFolder(2, 'duplicates', PHOTOS.length + 16)
  },
  'an administrator shows where photos were taken': async () => {
    const location = page.getByTestId('viewer').getByRole('link', { name: '59.93000, 30.33000' })
    const openRotated = async () => {
      await page.goto(`${BASE}/all`)
      await page.getByLabel('rotated.jpg', { exact: true }).first().click()
      await page.getByTestId('viewer').waitFor()
    }
    await openRotated()
    if ((await location.count()) > 0) {
      throw new Error('the location is shown before an administrator allows it')
    }
    await page.goto(`${BASE}/admin#admin-details`)
    await page.getByLabel('Show where photos were taken').check()
    await expectRequest('/settings/metadata', () => button('Save').click())
    await button('Save').waitFor({ state: 'hidden' })
    await openRotated()
    await location.waitFor()
  },
  'the map shows a located photo, opened from the viewer, and lists its photos': async () => {
    // The located rotated.jpg of the library belongs to the second user and is not shared, so the
    // administrator's map has none of it until the administrator uploads it too.
    await page.goto(BASE)
    await page.getByTestId('upload-files').setInputFiles(join(FIXTURES, 'rotated.jpg'))
    await page.getByLabel('rotated.jpg', { exact: true }).click()
    // The SPA fallback answers a missing file with the page, so the worker's type is checked.
    const worker = page.waitForResponse((r) => r.url().includes('maplibre-gl-worker'))
    // The request is asked for, whether or not the public server answers where the test runs.
    const tileRequest = page.waitForRequest((r) => r.url().startsWith(TILE_HOST))
    await page.getByTestId('viewer').getByRole('link', { name: '59.93000, 30.33000' }).click()
    await page.waitForURL(/\/map\?/)
    const type = (await worker).headers()['content-type']
    if (!type?.includes('javascript')) {
      throw new Error(`the map's worker is served as ${type}`)
    }
    // Tiles come from the public servers; that they are asked for is checked, what they show is not.
    await tileRequest
    const marker = page.locator('.fp-marker').first()
    await marker.waitFor()
    await marker.click()
    await page.getByTestId('map-photos').getByTestId('tile-open').first().waitFor()
    await page.getByRole('button', { name: 'Back to the map' }).click()
    await page.getByTestId('map-photos').waitFor({ state: 'detached' })
    // A photo opened from the list under the map goes back to the map by its coordinates, though
    // the address is the same page.
    await marker.click()
    await page.getByTestId('map-photos').getByTestId('tile-open').first().click()
    await page.getByTestId('viewer').getByRole('link', { name: '59.93000, 30.33000' }).click()
    await page.getByTestId('map-photos').waitFor({ state: 'detached' })
    await page.getByTestId('viewer').waitFor({ state: 'detached' })
    await page.locator('.fp-marker').first().waitFor()
    // The photo was uploaded for this step only: the steps after it count the library's photos.
    await page.evaluate(async (name) => {
      const list = await (await fetch('/api/v1/photos?limit=200')).json()
      const ids = list.items.filter((p) => p.name === name).map((p) => p.id)
      for (const action of ['trash', 'purge']) {
        const res = await fetch(`/api/v1/photos/${action}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ids }) })
        if (!res.ok) {
          throw new Error(`${action} answered ${res.status}`)
        }
      }
    }, 'rotated.jpg')
  },
  'the map asks OpenStreetMap for nothing where locations are hidden': async () => {
    const asked = []
    expectedRefusal = true
    await page.route('**/api/v1/photos/map*', (route) => route.fulfill({ status: 403, contentType: 'application/json', body: '{"error":"locations are hidden"}' }))
    page.on('request', (r) => {
      if (r.url().startsWith(TILE_HOST)) {
        asked.push(r.url())
      }
    })
    await page.goto(`${BASE}/map`)
    await page.getByText('Locations are hidden').waitFor()
    await page.waitForTimeout(1500)
    await page.unroute('**/api/v1/photos/map*')
    expectedRefusal = false
    if (asked.length > 0) {
      throw new Error(`the map asked OpenStreetMap for tiles with locations hidden: ${asked[0]}`)
    }
  },
  'zoom a photo to its own resolution, then choose originals for zooming and details in the profile': async () => {
    const image = page.getByTestId('viewer-image')
    const source = (want) =>
      waitFor(`the ${want} in the viewer`, (w) => document.querySelector('[data-testid=viewer-image]')?.dataset.source === w, want)
    const open = async (name) => {
      await page.goto(`${BASE}/all`)
      await page.getByLabel(name, { exact: true }).first().click()
      await image.waitFor()
    }

    // Without the profile setting, zooming enlarges the preview, no further
    // than the preview's own resolution, and never asks for the original.
    // large.jpg is 2400 × 1800, more than the screen and the viewer preview.
    const originals = []
    const countOriginals = (request) => request.url().endsWith('/original') && originals.push(request.url())
    page.on('request', countOriginals)
    await open('large.jpg')
    await source('preview')
    await image.click()
    await waitFor('the zoom', () => getComputedStyle(document.querySelector('[data-testid=viewer-image]')).transform !== 'none')
    await page.waitForTimeout(500)
    page.off('request', countOriginals)
    if (originals.length > 0) {
      throw new Error(`the viewer loaded originals the user did not ask for: ${originals.join(', ')}`)
    }
    await source('preview')
    await page.keyboard.press('Escape')
    await waitFor('the zoom to end', () => /^(none|matrix\(1, 0, 0, 1, 0, 0\))$/.test(getComputedStyle(document.querySelector('[data-testid=viewer-image]')).transform))
    await page.getByTestId('viewer').waitFor()

    // On a phone a tap and a pinch keep the point of the photo under the finger
    // in place, and a pinch scales with the distance between the fingers.
    await page.setViewportSize({ width: 375, height: 740 })
    try {
      await open('large.jpg')
      const settled = () =>
        waitFor('the zoom to settle', () => document.querySelector('[data-testid=viewer-image]').getAnimations().length === 0)
      const box = () => image.evaluate((i) => i.getBoundingClientRect().toJSON())
      const check = (what, before, after, point, scale) => {
        const share = (b) => [(point.x - b.x) / b.width, (point.y - b.y) / b.height]
        const [a, b] = [share(before), share(after)]
        if (Math.abs(a[0] - b[0]) > 0.01 || Math.abs(a[1] - b[1]) > 0.01 || Math.abs(after.width / before.width - scale) > 0.05) {
          throw new Error(`${what}: ${JSON.stringify({ before, after, point })}`)
        }
      }

      let before = await box()
      const previewWidth = await image.evaluate((i) => i.naturalWidth)
      if (previewWidth >= 2400) {
        throw new Error(`the viewer preview of large.jpg is ${previewWidth} px wide, as wide as the original`)
      }
      const tap = { x: before.x + before.width * 0.2, y: before.y + before.height * 0.3 }
      await page.mouse.click(tap.x, tap.y)
      await waitFor('the zoom', () => document.querySelector('[data-testid=viewer-image]').style.transform !== '')
      await settled()
      check('a tap zooms at the tapped point to the preview resolution', before, await box(), tap, previewWidth / before.width)
      await page.keyboard.press('Escape')
      await waitFor('the zoom to end', () => document.querySelector('[data-testid=viewer-image]').style.transform === '')
      await settled()

      before = await box()
      // Through the photo's middle line: the photo, still lower than the screen,
      // keeps its middle in place vertically.
      const pinch = { x: 120, y: before.y + before.height / 2 }
      await image.evaluate((image, { x, y }) => {
        const at = (type, id, dx) =>
          image.dispatchEvent(new PointerEvent(type, { bubbles: true, pointerId: id, pointerType: 'touch', clientX: x + dx, clientY: y }))
        at('pointerdown', 1, -50)
        at('pointerdown', 2, 50)
        for (const d of [60, 80, 100]) {
          at('pointermove', 1, -d)
          at('pointermove', 2, d)
        }
        at('pointerup', 1, -100)
        at('pointerup', 2, 100)
      }, pinch)
      check('a pinch zooms between the fingers', before, await box(), pinch, 2)
    } finally {
      await page.setViewportSize({ width: 1280, height: 800 })
    }

    await page.goto(`${BASE}/profile#profile-viewer`)
    await expectRequest('/me', () => page.getByLabel('Load originals when zooming in').click())
    await expectRequest('/me', () => page.getByLabel('Location', { exact: true }).click())
    // The large.jpg seen so far is the second user's: only its owner gets the original, so the
    // setting changes nothing there.
    await open('large.jpg')
    await image.click()
    await page.waitForTimeout(500)
    await source('preview')

    // The setting loads the original only for zooming, of the user's own photo. The administrator
    // uploads one for this step only, as the steps after it count the library's photos.
    await page.goto(BASE)
    await page.getByTestId('upload-files').setInputFiles(join(FIXTURES, 'large.jpg'))
    await page.getByLabel('large.jpg', { exact: true }).click()
    await image.waitFor()
    await page.waitForTimeout(500)
    await source('preview')
    await image.click()
    await source('original')
    await waitFor('the zoom to the original resolution', () =>
      Math.abs(document.querySelector('[data-testid=viewer-image]').getBoundingClientRect().width - 2400) < 2)
    await page.evaluate(async (name) => {
      const list = await (await fetch('/api/v1/photos?limit=200')).json()
      const ids = list.items.filter((p) => p.name === name).map((p) => p.id)
      for (const action of ['trash', 'purge']) {
        const res = await fetch(`/api/v1/photos/${action}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ids }) })
        if (!res.ok) {
          throw new Error(`${action} answered ${res.status}`)
        }
      }
    }, 'large.jpg')
    await open('rotated.jpg')
    await source('preview')
    if ((await page.getByTestId('viewer').getByRole('link', { name: '59.93000, 30.33000' }).count()) > 0) {
      throw new Error('the viewer shows the location the user hid')
    }
  },
  'the owner turns a photo in the viewer, the preview turns at once, and turns back': async () => {
    // The second user has a copy of every fixture: open the administrator's own.
    await page.goto(`${BASE}/all`)
    const copies = page.getByLabel('landscape.webp', { exact: true })
    await copies.first().waitFor()
    let own = false
    for (let i = 0; i < (await copies.count()) && !own; i++) {
      await copies.nth(i).click()
      await page.getByTestId('viewer-image').waitFor()
      // The menu has the turns for the owner alone, once the photo's own answer has come.
      await page.getByTestId('viewer-more').click()
      const menu = page.locator('.v-overlay--active .v-list')
      await menu.waitFor()
      own = (await page.getByTestId('viewer-rotate-right-button').count()) > 0
      // The menu stays open for the first turn: one opened again while it
      // still closes is closed by the same click.
      if (!own) {
        await closeWithEscape(menu)
        await page.keyboard.press('Escape')
      }
    }
    if (!own) {
      throw new Error('no copy of landscape.webp offers to rotate it')
    }
    const shape = (want) =>
      waitFor(`a ${want} viewer preview`, (w) => {
        const image = document.querySelector('[data-testid=viewer-image]')
        return image?.complete && image.naturalWidth > 0 && (image.naturalWidth > image.naturalHeight) === (w === 'landscape')
      }, want)
    await shape('landscape')
    await expectRequest('/rotate', () => page.getByTestId('viewer-rotate-right-button').click())
    await shape('portrait')
    await expectRequest('/rotate', () => viewerMenu('viewer-rotate-left-button'))
    await shape('landscape')
    await page.keyboard.press('Escape')
  },
  'Spectrum persists and switching back restores Standard Glass': async () => {
    await page.goto(BASE)
    const appearance = button('Appearance')
    await appearance.click()
    await button('Glass').click()
    await waitFor('Glass mode', () => document.documentElement.classList.contains('glass'))

    const spectrum = () => waitFor('the independent Spectrum theme', () =>
      document.querySelector('.v-application.v-theme--spectrum') && !document.documentElement.classList.contains('glass'))
    await button('Spectrum').click()
    await spectrum()
    await page.reload()
    await spectrum()

    await page.getByTestId('tile-open').first().click()
    await waitFor('the viewer to cover the viewport in Spectrum', () => {
      const box = document.querySelector('[data-testid=viewer]')?.getBoundingClientRect()
      return box && [box.left, box.top, box.right - innerWidth, box.bottom - innerHeight]
        .every((edge) => Math.abs(edge) < 1)
    })
    await closeWithEscape(page.getByTestId('viewer'))

    await appearance.click()
    await button('Standard').click()
    await waitFor('restored Glass mode', () =>
      document.documentElement.classList.contains('glass') && !document.querySelector('.v-application.v-theme--spectrum'))
    await page.locator('[aria-labelledby=contrast-title]').getByRole('button', { name: 'System', exact: true }).click()
    await appearance.click()
  },
  'on a phone the menu opens over the page': async () => {
    await page.setViewportSize({ width: 375, height: 740 })
    try {
      await page.goto(BASE)
      await previews(3)
      // A closed menu stays in the page, moved off the left edge of the screen.
      const albums = page.getByRole('link', { name: 'Albums' })
      const menu = (shown) =>
        waitFor(shown ? 'the menu' : 'the menu to hide', (want) => {
          const box = [...document.querySelectorAll('a')].find((a) => a.ariaLabel === 'Albums')?.getBoundingClientRect()
          return box && box.right > 0 === want
        }, shown)
      await menu(false)
      await button('Expand menu').click()
      await menu(true)
      await albums.click()
      await page.waitForURL(`${BASE}/albums`)
      await menu(false)
    } finally {
      await page.setViewportSize({ width: 1280, height: 800 })
    }
  },
  'square previews from the profile are about 200 pixels on any screen, and larger when chosen': async () => {
    await page.goto(`${BASE}/profile`)
    await expectRequest('/me', () => page.getByLabel('Show square previews').click())
    await page.goto(BASE)
    await previews(3)
    // A wide grid aims at 200 CSS pixels and fits a whole number of squares in a row.
    await waitFor('square tiles of about 200 pixels', () => {
      const boxes = [...document.querySelectorAll('[data-testid=tile]')].map((t) => t.getBoundingClientRect())
      return boxes.length > 0 && boxes.every((b) => Math.abs(b.width - b.height) < 1 && b.width > 150 && b.width < 250)
    })
    const side = await tile(0).evaluate((t) => t.getBoundingClientRect().width)

    // Large tiles aim at 280 pixels, and the setting is restored for the steps after.
    await page.goto(`${BASE}/profile`)
    await expectRequest('/me', () => page.getByTestId('grid-size').getByRole('button', { name: 'Large' }).click())
    await page.goto(BASE)
    await previews(3)
    await waitFor(
      'large square tiles',
      (medium) => {
        const boxes = [...document.querySelectorAll('[data-testid=tile]')].map((t) => t.getBoundingClientRect())
        return boxes.length > 0 && boxes.every((b) => Math.abs(b.width - b.height) < 1 && b.width > medium + 40)
      },
      side,
    )
    await page.goto(`${BASE}/profile`)
    await expectRequest('/me', () => page.getByTestId('grid-size').getByRole('button', { name: 'Medium' }).click())
  },
  'the profile switches the interface to Russian, kept after a reload, and back': async () => {
    await page.goto(`${BASE}/profile`)
    // A select's input sits under the field's own box, which takes the click.
    await page.getByLabel('Interface language').locator('..').click()
    await expectRequest('/me', () => page.getByRole('option', { name: 'Русский' }).click())
    await page.getByText('Язык интерфейса').waitFor()
    await page.goto(`${BASE}/albums`)
    await page.getByRole('heading', { name: 'Альбомы', level: 1 }).waitFor()
    await waitFor('the page language is Russian', () => document.documentElement.lang === 'ru')

    await page.goto(`${BASE}/profile`)
    // A select's input sits under the field's own box, which takes the click.
    await page.getByLabel('Язык интерфейса').locator('..').click()
    // The list opens scrolled to the chosen language and renders only the options in view, so
    // Automatic, the first one, exists only after the list goes back to the top. Vuetify keeps
    // scrolling to the chosen option while the menu opens, so scrolling by hand loses to it; Home
    // moves through Vuetify itself.
    await page.getByRole('listbox').waitFor()
    await page.keyboard.press('Home')
    await expectRequest('/me', () => page.getByRole('option', { name: 'Автоматически' }).click())
    // The browser is set to en-US, so Automatic means English.
    await page.getByText('Interface language').waitFor()
  },
  'a video plays in the viewer, and a motion photo plays its motion': async () => {
    await page.goto(BASE)
    await page.getByTestId('upload-files').setInputFiles(['video.mp4', 'motion.jpg'].map((f) => join(FIXTURES, f)))
    await previews(5)
    await page.getByTestId('tile-video').getByText('0:02').waitFor()
    await page.getByTestId('tile-motion').waitFor()
    // Every file here was processed, so none may be marked as failed.
    const failed = await page.getByTestId('tile-failed').count()
    if (failed > 0) {
      throw new Error(`${failed} processed photos are marked as failed`)
    }

    await page.getByLabel('video.mp4', { exact: true }).click()
    const video = page.getByTestId('viewer-video')
    await video.waitFor()
    // The camera details show at the bottom, and must leave the video's controls clear.
    await page.getByTestId('camera').getByText('iPhone 15').waitFor()
    const covered = await video.evaluate((v) => {
      const box = v.getBoundingClientRect()
      return document.elementFromPoint(box.left + box.width / 2, box.bottom - 20) !== v
    })
    if (covered) {
      throw new Error('the bar with the camera details covers the controls of the video')
    }
    await video.evaluate((v) => v.play())
    await waitFor('the video to play', () => document.querySelector('[data-testid=viewer-video]')?.currentTime > 0)
    // A video that plays shows neither the poster beside it nor the message for an unplayable one.
    if ((await page.getByTestId('video-unplayable').count()) > 0) {
      throw new Error('the viewer shows a video that plays as unplayable')
    }
    // The owner chooses the original or the video without its metadata.
    await page.getByTestId('viewer-download').click()
    for (const [variant, name] of [['original', 'video.mp4'], ['clean', 'video.mov']]) {
      const item = page.getByTestId(`viewer-download-${variant}`)
      await item.waitFor()
      const response = await page.request.get(new URL(await item.getAttribute('href'), BASE).href)
      if (!response.ok() || !response.headers()['content-disposition']?.includes(name)) {
        throw new Error(`the ${variant} download answers ${response.status()}, ${response.headers()['content-disposition']}`)
      }
    }
    await page.keyboard.press('Escape')
    await page.getByTestId('viewer-download-original').waitFor({ state: 'hidden' })
    await page.keyboard.press('Escape')

    await page.getByLabel('motion.jpg', { exact: true }).click()
    await page.getByTestId('viewer-motion-button').click()
    await page.getByTestId('viewer-motion').waitFor()
    // The motion lasts a second, and the photo comes back after it.
    await waitFor('the motion to end', () => !document.querySelector('[data-testid=viewer-motion]'))
    await page.keyboard.press('Escape')

    // The type filter keeps the video alone.
    await openFilters()
    await page.getByRole('combobox', { name: 'Any of these types' }).click()
    await page.getByRole('option', { name: /Videos.*1 photo/ }).click()
    await page.keyboard.press('Escape')
    await closeFilters()
    await tiles(1)
    await page.getByTestId('applied-filters').getByRole('button', { name: 'Clear all filters' }).click()
    await tiles(5)
  },
  'memories show the photos of this day in earlier years, in a strip and on a page': async () => {
    // The page's clock stands on the day the video was taken, two years on, so
    // that no photo of the run is from the current year. It stays so for the
    // rest of the run, which has no test that depends on the date.
    await page.clock.setFixedTime(new Date('2026-06-01T12:00:00'))
    await page.goto(BASE)
    await page.getByTestId('memory-card').getByText('2 years ago').waitFor()
    await page.getByRole('link', { name: 'See all' }).click()
    await page.getByTestId('month').getByText(/^2 years ago/).waitFor()
    await page.getByTestId('tile-video').waitFor()
  },
  'deleting for good deletes the listed files of a library folder, and removing the folder leaves the rest': async () => {
    const inApp = (script, user = '1000') =>
      execFileSync('docker', ['compose', '-f', join(here, '../../deploy/compose.e2e.yaml'), 'exec', '-T', '-u', user, 'app', 'sh', '-c', script], { encoding: 'utf8' })
    inApp('chmod 777 /data/folders', 'root') // A new volume belongs to root.
    inApp(`mkdir -p /data/folders/lightroom && cd /data/folders/lightroom &&
      cp /data/import/huawei.jpg IMG_1.jpg && cp IMG_1.jpg copy.jpg && cp /data/import/microvideo.jpg IMG_2.jpg && echo '<x/>' > IMG_1.xmp && sleep 2`)
    await page.goto(`${BASE}/library-folders`)
    await page.getByRole('combobox', { name: 'Owner' }).click()
    await page.getByRole('option', { name: 'admin', exact: true }).click()
    await page.getByRole('combobox', { name: 'Folder' }).click()
    await page.getByRole('option', { name: 'lightroom', exact: true }).click()
    await button('Add folder').click()
    const row = page.getByTestId('library-folder')
    await row.getByText('added: 2').waitFor({ timeout: 30_000 })
    await row.getByLabel('Delete files').click()
    await expectRequest('/library-folders/1', () => dialog().getByRole('button', { name: 'Delete files' }).click())

    await page.goto(`${BASE}/`)
    await button('Filters').click()
    await page.getByRole('combobox', { name: 'Any of these folders' }).click()
    await page.getByRole('option', { name: 'lightroom' }).click()
    await tiles(2)
    await new Promise((done) => setTimeout(done, 700))
    await page.screenshot({ path: join(RESULTS, 'folder-filter.png') })

    await page.evaluate(async () => {
      const { items } = await (await fetch('/api/v1/photos?limit=100')).json()
      const ids = items.filter((p) => p.name === 'IMG_1.jpg').map((p) => p.id)
      await fetch('/api/v1/photos/trash', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ids }) })
    })
    await page.goto(`${BASE}/trash`)
    await button('Empty trash').click()
    await page.getByTestId('purge-files').getByText('lightroom/IMG_1.jpg').waitFor()
    await page.getByTestId('purge-files').getByText('lightroom/IMG_1.xmp').waitFor()
    await page.getByTestId('purge-stay').getByText('lightroom/copy.jpg').waitFor()
    await new Promise((done) => setTimeout(done, 700)) // The dialog has opened.
    await page.screenshot({ path: join(RESULTS, 'purge-files.png') })
    await expectRequest('/photos/purge', () => dialog().getByRole('button', { name: 'Empty trash' }).click())
    await page.getByText('The trash is empty').first().waitFor()

    await page.goto(`${BASE}/library-folders`)
    await row.getByRole('button', { name: 'Remove' }).click()
    await expectRequest('/library-folders/1', () => dialog().getByRole('button', { name: 'Remove' }).click())
    await row.waitFor({ state: 'detached' })
    const left = inApp('ls -A /data/folders/lightroom').trim().split('\n').sort().join(' ')
    if (left !== 'IMG_2.jpg copy.jpg') {
      throw new Error(`the folder holds ${left}, want IMG_2.jpg and copy.jpg`)
    }
  },
  'the server agrees with the screen': async () => {
    const [library, trash] = [await apiTotal('photos'), await apiTotal('photos/trash')]
    if (library !== 5 || trash !== 0) {
      throw new Error(`the library has ${library} photos and the trash ${trash}, want 5 and 0`)
    }
  },
}

let failed = false
for (const [name, run] of Object.entries(steps)) {
  try {
    await run()
    console.log(`ok    ${name}`)
  } catch (error) {
    failed = true
    const shot = join(RESULTS, 'failure.png')
    await page.screenshot({ path: shot }).catch(() => {})
    console.error(`FAIL  ${name}\n      ${String(error.message).split('\n')[0]}\n      Screenshot: ${shot}`)
    break
  }
}

if (problems.length > 0) {
  failed = true
  console.error(`The browser reported problems:\n${[...new Set(problems)].map((p) => `  ${p}`).join('\n')}`)
}

await browser.close()
process.exit(failed ? 1 : 0)
