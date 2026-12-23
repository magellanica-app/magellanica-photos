# Improvements

Improvements after stages 0 to 6 of the [roadmap](roadmap.md). Numbers are stable, as other documents refer to them, and do not give an order of priority. The status in this table and in each section are updated together.

| # | Improvement | Status | Left to do |
|---:|---|---|---|
| 1 | [Administration page](#1-administration-page) | Done | |
| 2 | [Timeline for large libraries](#2-timeline-for-large-libraries) | Done | |
| 3 | [Camera and lens filters](#3-camera-and-lens-filters) | Done | |
| 4 | [Shared photos in the timeline](#4-shared-photos-in-the-timeline) | Done | |
| 5 | [PatternFly look](#5-patternfly-look) | Done | |
| 6 | [Finding the same object or place](#6-finding-the-same-object-or-place-experiment) | Planned | The whole experiment |
| 7 | [Interface language](#7-interface-language) | Done | |
| 8 | [Place names in the viewer](#8-place-names-in-the-viewer) | Planned | Everything |
| 9 | [OPPO motion photos and older Huawei moving pictures](#9-oppo-motion-photos-and-older-huawei-moving-pictures) | Planned | A real OPPO file; a backfill for old Huawei photos |
| 10 | [Import from Google Takeout and iCloud](#10-import-from-google-takeout-and-icloud) | Takeout done, iCloud plan drafted | iCloud: a real export from the library's owner (step 0), then the build |
| 11 | [Grid tile size](#11-grid-tile-size) | Done | |
| 12 | [Upload into an album, and whole folders](#12-upload-into-an-album-and-whole-folders) | Done | Check "Choose folder" on iPhone and Android |
| 13 | [Public links to albums](#13-public-links-to-albums) | Built; checked in the browser test only | A check from outside the home network, on the public demo behind its tunnel |
| 14 | [Memories: on this day](#14-memories-on-this-day) | Done, released in 0.2.0 | |
| 15 | [Wait for the copy of an HDR video](#15-wait-for-the-copy-of-an-hdr-video) | Done | Check in Firefox on the NAS |
| 16 | [Ten interface languages](#16-ten-interface-languages) | Done | Check date fields and fonts in Chinese, Japanese and Korean |
| 17 | [RAW photos from cameras](#17-raw-photos-from-cameras) | Done, released in 0.1.0 | NAS checks 2, 3, 4, 6 and 7 |
| 18 | [Lightroom XMP sidecars](#18-lightroom-xmp-sidecars) | Draft plan | Open questions 2 to 4; builds on 19 |
| 19 | [Library folders indexed in place](#19-library-folders-indexed-in-place) | Built; checked on the development stack only | Step 6: a check on the NAS with a copy of a real Lightroom folder, and with the transcoder built from the branch |
| 20 | [Safer RAW decoding](#20-safer-raw-decoding) | Done, released in 0.1.1 | |
| 21 | [Map](#21-map) | Done, released in 0.2.0 | Check the map on a phone and with a larger library |
| 22 | [Demo activity log](#22-demo-activity-log) | Implemented | Deploy and enable on the public demo |
| 23 | [Sign in with OIDC](#23-sign-in-with-oidc) | Built; checked with Google on 2026-11-25 | Apple and Yandex ID |
| 24 | [Two-factor sign-in (TOTP)](#24-two-factor-sign-in-totp) | Built; checked with an authenticator app on 2026-11-25 | The browser test does not cover it |
| 25 | [Near-duplicates and bursts](#25-near-duplicates-and-bursts) | Step 1 built; checked by hand on 2026-12-02 | Stacks in the timeline with the profile setting; the limits as settings; the burst check without the ML service |
| 26 | [People](#26-people) | Built; grouping fixed and calibrated on one instance; pages redone on 2026-12-02 | Check the limit of 0.50 on an instance with more people; a check of the new pages by hand |
| 27 | [Manual rotation](#27-manual-rotation) | Built; checked in tests and the browser test | A check on a photo on its side with faces, on the NAS |
| 28 | [Comparing photos](#28-comparing-photos) | Built; checked by hand on 2026-12-02 | A step in the browser test |
| 29 | [Device tokens and QR pairing for API clients](#29-device-tokens-and-qr-pairing-for-api-clients) | Built; checked with the API, a simulator client and the web dialog in Chrome | A check with a real phone; resumable uploads are 36 |
| 30 | [Shared content without a page of its own](#30-shared-content-without-a-page-of-its-own) | Done; checked in backend tests, the browser test, on the development stack and by hand | |
| 31 | [Faces only in chosen albums](#31-faces-only-in-chosen-albums) | Done; checked in backend tests, with a script on the development stack and by hand | |
| 32 | [The viewer's star does not blink](#32-the-viewers-star-does-not-blink) | Planned | Everything |
| 33 | [Albums others can add to](#33-albums-others-can-add-to) | Built; checked in backend tests, the browser test and on the development stack | A check by hand, with a phone over WebDAV |
| 34 | [Videos without metadata, and a choice of download](#34-videos-without-metadata-and-a-choice-of-download) | Done; checked in backend tests, the browser test and by hand | |
| 35 | [Find by file name, and sort by date added](#35-find-by-file-name-and-sort-by-date-added) | Done | |
| 36 | [Resumable uploads](#36-resumable-uploads) | Built, in the server and the apps; checked on the development stack with a simulator and an emulator | S3 multipart in the apps; a check with real phones away from home |
| 37 | [HTTPS from the application itself](#37-https-from-the-application-itself) | Built; checked in backend tests | A check with the NAS and real phones |
| 38 | [Paired phones: leave on removal, expire when idle](#38-paired-phones-leave-on-removal-expire-when-idle) | The server is built; checked in backend tests | The apps: leave on removal, the warning, the message |
| 39 | [Demo mode: an account for each visitor](#39-demo-mode-an-account-for-each-visitor) | Built, in the server and the web client; checked in backend tests and a type check | Turning it on at the public demo: Google client, baseline, host files; a pass in a browser |
| 40 | [Disk space: a reserve on every volume](#40-disk-space-a-reserve-on-every-volume) | Built; checked in backend tests and the backup script against a temporary database | A check on a NAS install and on the public demo |

## 1. Administration page

**Status:** done.

A page for administrators at `/admin`, with the image processing settings. They are stored in the database and read for each photo, so a change applies to the next photo processed.

| Setting | Default | Range |
|---|---:|---|
| Preview format | WebP | WebP, JPEG |
| WebP quality | 75 | 1–100 |
| WebP compression effort | 2 | 0–6 |
| JPEG quality | 80 | 1–100 |
| Grid preview size, shortest side | 400 px | 200–800 |
| Viewer preview size | 2048 px | 1024–4096 |

Purely technical settings stay in the environment, such as the number of workers. Stripping metadata, auto-rotation and sRGB conversion are not configurable. Users and folder imports remain separate pages.

Settings apply to new photos only. The `render-grid` command makes the grid previews of all photos again, as described in the [deployment guide](deployment.md#making-grid-previews-again). Regenerating all previews from the administration page would be a separate improvement, since it is a background task that takes hours and needs progress and protection from running twice.

## 2. Timeline for large libraries

**Status:** done.

The timeline loads month by month from counts the server gives first, with month titles and a scrubber with the years. A month near the screen loads all of its pages; months far from it are only counted. The trash keeps loading page by page, with a spinner at the end of the list and a retry button when a page fails. Decisions are in the [architecture](architecture.md#decisions).

Loaded months stay in memory. Unloading the months far from the screen is left for when a library makes it necessary.

## 3. Camera and lens filters

**Status:** done.

The timeline filters by camera and by lens, next to the tags and dates. On a phone they sit behind one button with the dates. The counts in each list take the other filters into account. Decisions are in the [architecture](architecture.md#decisions).

The lists offer the photos the timeline shows, including other users' photos when it shows them. Other pages, such as albums, have no such filters yet.

## 4. Shared photos in the timeline

**Status:** done.

A user who had uploaded nothing saw an empty timeline, even with photos and albums shared with them. The timeline now also shows the other users' photos that the user can see, with a "Mine / All" switch that is saved for the user and on by default. Decisions are in the [architecture](architecture.md#decisions).

## 5. PatternFly look

**Status:** done.

The interface follows [PatternFly 6](https://www.patternfly.org/) on top of Vuetify, with fuchsia in place of the PatternFly blue. Decisions are in the [architecture](architecture.md#decisions).

Done:

- Colors from the PatternFly 6 tokens in light, dark and high contrast themes, and a glass mode with translucent surfaces.
- Red Hat Text and Red Hat Display fonts.
- Pill buttons, 6px form controls, 16px cards and menus, 24px dialogs, joined toggle groups.
- The app bar and navigation on the page background, the content in a rounded panel, the current navigation item on a light plate.
- A theme menu in the app bar with the color scheme and the contrast mode, kept in the browser.
- Form fields with the label above, a mark on required fields and the helper text below, through the `AppFormGroup` wrapper. Filters in toolbars show a placeholder inside instead of a label, and the timeline button that resets them reads "Clear all filters".
- Dialogs on the `AppDialog` wrapper, with the filled primary button on the left, a link-style Cancel after it and a red button for destructive actions.
- The PatternFly type scale: 14px body text, fields and lists, and headings sized by level (h1 1.5rem, h2 1.25rem, h3 1.125rem).
- PatternFly font weights and spacing: regular button text, 600 for headings, form labels and badges, no letter spacing, 12px tooltips.
- Cyrillic in Inter. The Red Hat fonts have none, and PatternFly leaves it to Helvetica or Arial, so dates in Russian looked out of place. Only the Cyrillic file of Inter is bundled, scaled to 92% to sit with Red Hat Text, and the browser loads it only for pages with Cyrillic text. Headings take it at most at weight 500, which matches Red Hat Display at 600.
- PatternFly alerts: a border, an icon and a title in the status color. Notices about finished actions are toast alerts stacked in the top right corner, under the app bar so that they leave the Upload button visible; errors stay until closed.
- Applied filters on the timeline as chip groups under the toolbar, one per category with its own clear button, and "Clear all filters". The tag, camera and lens fields show only a count of chosen values.
- Page headers on the `AppPageHeader` wrapper: breadcrumbs, the title, a short description where it helps and the page actions on the right, with the PatternFly section padding of 16px and 24px. Every page has one except the timeline, which keeps its height for photos. An album shows "Albums / Trip" or "Shared with me / Trip" instead of a back arrow. Pages without a photo grid scroll as a whole, with their content aligned to the header.
- PatternFly tables and tabs. Tables are compact, with a line under every row including the last, column titles at 12px in bold, and the outer columns lined up with the page title. Tabs have a line under the whole row, the current tab underlined in fuchsia with rounded ends, the others in the subtle text color, and 8px of padding at the sides.
- PatternFly empty states on the `EmptyState` component: a 56px icon in a subtle color, red for a failure, the title, a line of text and the action that leads out. The empty timeline offers "Upload photos", no matching photos "Clear all filters", no albums "Create an album", an empty album and no tags "Open the timeline", and a failed load "Retry".
- Date filters on Vuetify's `VDateInput` instead of the browser's own date field: an outlined field with "From" or "To" and the format hint inside, a calendar button, and a calendar popover in the application's theme. Dates are typed and shown the way the browser's language writes them, in the fields, the calendar and the filter chips, while the address keeps YYYY-MM-DD.
- Focus rings: a 2px outline in fuchsia on keyboard focus, in place of Vuetify's tinted overlay. It sits 2px outside buttons, links, chips and cards, inside list items, tabs, joined buttons and the logo link where the container would cut it off, and around the track of a switch and the box of a checkbox. A focused field draws its outline in fuchsia too.
- Font Awesome Free icons in place of Material Design Icons, as in PatternFly. Each SVG is bundled on its own, so only the icons in use reach the browser, and no icon font is loaded. The glyph takes two thirds of Vuetify's icon box, which gives PatternFly's 16px icons in lists and 14px in buttons; empty states keep 56px. Vuetify's own icons, such as the dropdown caret, the checkbox and the calendar, come from the same set.

A second visual style like PatternFly's Project Felt is out of scope for now.

## 6. Finding the same object or place: experiment

**Status:** planned, not started.

The user selects an object in a photo, such as a house, and gets the other photos of the same object or place. The SigLIP 2 vector describes the whole frame by its meaning, so it finds similar houses rather than the same one, and misses photos where the object takes only a corner of the frame. The experiment checks how far the current vectors go before anything is added to the API or the interface.

Plan:

1. A script in `ml/`, with no changes to the API or the interface. Test data: two or three photos of the same house or place from different angles, added to the development library if `samples` has none.
2. Candidates: crop the selected region from the viewer preview, embed it with the existing image embedding and take the nearest photos. When the photo has a location, also try a filter by distance from it: for the same place it is often the strongest signal and needs no ML.
3. If the results are similar but not the same object: re-rank the first 100–200 candidates by local features with geometric verification (LightGlue with ALIKED or DISK features, RANSAC). Not SuperPoint, whose weights have a non-commercial license. In the service this would be a new stateless endpoint, such as `POST /match`, taking the crop and the candidates' previews and returning the number of matched points for each.
4. If objects in a corner of the frame are still missed: try several vectors per photo for parts of the frame, such as a 2×2 grid and the center, or DINOv2 (Apache 2.0) as a second vector type, which tells specific objects apart better than SigLIP.

Record the results here: what each step found on the test photos and how long it took. Unlike similar photos, a search by a selected region needs the ML service to be running. Any new model or dependency is agreed on before it is added.

## 7. Interface language

**Status:** done.

The interface in English and Russian, with the language chosen in the profile. Decisions are in the [architecture](architecture.md#decisions), and how to add a string is in the [development guide](development.md#interface-text).

Done:

- vue-i18n, with the messages in `frontend/src/i18n/en.ts` and `ru.ts`. Every string of the interface moved there, including page titles, empty states, toast alerts, form hints, accessible names and the errors the interface shows. Counts use plural forms, three in Russian.
- A "Language" field in the profile: Automatic, English, Русский, each language named in itself. Automatic, the default, takes the first of the browser's languages that the interface has, or English. The choice is stored with the user (`language` on `/me`), so it applies on every device, right after login. Before login the browser's language applies.
- Vuetify's own texts follow the chosen language through its vue-i18n adapter. Dates and numbers do too: the date filters, month titles, the viewer, tables and the shooting details. English keeps the browser's English region, such as en-GB, and is en-US otherwise.
- API errors stay in English. The interface matches the messages it knows, such as a wrong password or a taken login, and shows its own text; others are shown as the server wrote them. Processing and import errors on the administration and import pages stay as the server wrote them.
- `make e2e` switches the profile to Russian, checks a translated page after a reload, and switches back.

## 8. Place names in the viewer

**Status:** planned, not started.

The viewer shows the name of the place where a photo was taken in place of its coordinates. Decisions are in the [architecture](architecture.md#decisions).

Plan:

1. A table of populated places from the GeoNames `cities1000` dump, with their names in English and Russian from the alternate names, loaded by a command or a migration. GeoNames asks for attribution under CC BY 4.0, so the documentation and the interface credit it.
2. Processing finds the nearest place to the photo's location and keeps its identifier with the photo. A periodic job does the same for photos processed before, as the embedding job does.
3. The API returns the place with the location, in the language of the request, under the same administrator setting. The interface shows "Town, region, country" with the map link on it, and hides it with the location.
4. Backend tests: the nearest place, the language fallback, and no place name when locations are hidden.

The user's interface language is stored with the user (improvement 7), so the API can pick the language of a name from it, and from the browser's `Accept-Language` when it is automatic.

## 9. OPPO motion photos and older Huawei moving pictures

**Status:** planned, not started.

Motion photos play for Google's formats (Motion Photo and the older MicroVideo, Xiaomi included), Samsung's, and Huawei and Honor moving pictures. Two gaps are left:

1. **OPPO, OnePlus and realme.** Descriptions of the format say it is a Google Motion Photo with OPPO's own XMP fields (`OLivePhotoVersion`, `MotionPhotoOwner`), so `MotionPhotoVideo` should already find the video. No real file has confirmed it. Get an original from a phone with Live Photo on, sent as a file rather than as a photo in a messenger, which drops the video, and check it with `exiftool -b -MotionPhotoVideo` and `ffprobe`. If no phone is at hand, a file from an OPPO converter checks the parsing but not what a phone writes. Scanning Wikimedia Commons originals in bulk does not work: upload.wikimedia.org answers 429 even at one request a second.
2. **Huawei and Honor photos processed before 2026-11-12.** Their stored tags do not tell a moving picture apart, so `backfill_motion` does not find them. It could read the end of the file of every Huawei and Honor photo by `Make`, once rather than daily, for example with a mark that the check was done.

## 10. Import from Google Takeout and iCloud

**Status:** Google Takeout done: steps 0 to 6 merged into `master` by 2026-11-17, step 7 (tests) done on 2026-11-18. iCloud: plan drafted on 2026-11-22, waiting for a real export.

Steps 0 to 6 were checked on the development stack with real exports, except 6d, which backend tests cover. Step 7 added a backend test of a whole export, imported a whole real export on the NAS and measured the timeline on a large synthetic library.

People leaving Google Photos or iCloud take their library with them as an export. The files are there, but part of what the service knew about them is not in the files: dates and locations of photos without EXIF, places the owner corrected, descriptions, favorites, the archive and albums. An import reads these next to the files.

Decided on 2026-11-15:

- Both services are imported from their exports only. Google removed reading a whole library from the Photos Library API on 2025-03-31, so a token gives nothing to import. iCloud Photos has no public API, and the private web API of icloud.com, which icloudpd uses, needs the Apple ID session to be renewed with a 2FA code every two months, does not work with Advanced Data Protection and breaks when Apple changes the login. icloudpd is not used, neither inside the application nor next to it.
- An import is a kind of folder scan, run by an administrator for an owner in the same scan root. It reads an unpacked export, `.zip` parts and `.tgz` parts, so the parts do not need unpacking by hand.
- Metadata from the export fills what the file lacks or got wrong. An EXIF date with an offset stays. A date without an offset, or no date, gives way to `photoTakenTime` from the JSON: the application reads a date without an offset as UTC and the interface shows dates in the browser's time zone, so such photos already appear shifted by it (by 3 hours in Moscow), while the Takeout time is the real moment, with the time zone and the owner's corrections that Google applied. Google Photos lets the owner add a location only to a photo whose file has none; it cannot change a location from the file. So a `geoData` that is not 0,0 fills the location of a file without one, and a file's own location stays. A `geoData` of 0,0 means "unknown" and never clears a location the file has. The shift of dates without an offset outside imports is a problem of its own, not solved here.
- An edited copy (`IMG_1-edited.jpg`, or the word in the language of the account) is linked to its original as a version of it, the way a Live Photo video is linked to its photo. Both use one link, "hidden under", kept in a table of its own with the kind of link, in place of `live_photo_id` (decided on 2026-11-17, see step 5); pairs of RAW and JPEG, bursts and duplicates could use it later. Until the versions step, edited copies are imported as photos of their own, and the import remembers each pair, so that a job links the pairs already imported with no new import. The grid and the viewer show the edited copy, as Google Photos did, with a switch to the original in the viewer. The date, location and favorite come from the original's JSON. The hidden version follows the shown one into the trash, albums and shares.
- Photos that other people added to a shared album are imported for the owner of the import, so that the album is whole.
- Descriptions, favorites and the archive are imported, and each becomes a feature of the application:
  - A description is shown in the viewer's details and its owner can edit it there. Searching by description comes later.
  - A favorite is each user's own mark, on any photo they can see. Others do not see it.
  - The archive is each user's own too: an archived photo leaves that user's timeline and stays in albums, search and an "Archive" page.

Plan for Google Takeout:

0. **A real export first.** The naming rules below come from reports by other projects, and Google has changed them before. Before the matcher is written, a small Takeout is made of one or two albums with an edited photo, a screenshot and an iPhone Live Photo in them, and `testdata` is built from its real names. It answers three questions: whether an edited copy has no JSON of its own and shares the original's, which would find it by "no JSON, same folder and extension, the original's name and a suffix" with no list of words in each language; whether the photo and the video of a Live Photo still share `ContentIdentifier` after Google, as pairing by name is ruled out in the [architecture](architecture.md#decisions); and what the year folders and `metadata.json` of albums look like.

   What a real export showed on 2026-11-15: two one-part exports of an account in Russian, a `.zip` of the whole library (837 files: JPEG and one `.3gp`) and a `.tgz` of one album, whose entries are the same as that album's folder in the `.zip`. The `.zip` sets the UTF-8 flag on its names; macOS `unzip -l` still shows them garbled.
   - **Edited copies: answered, yes.** All 68 files without a JSON are edited copies, `IMG_1-отредактировано.jpg` next to `IMG_1.jpg`; every JSON has its file. The word is the last `-` segment (`20190921-_MG_5983-отредактировано.jpg`), and all 68 pairs have the same EXIF `DateTimeOriginal`, a check that needs no list of words.
   - **Live Photos: answered in a second export, yes.** See below.
   - **Folders.** Year folders are localized too (`Фото 2013 г.`). The album file is `метаданные.json`, not `metadata.json`, while the sidecar suffix `.supplemental-metadata.json` stays English. An album's file has `title`, and sometimes `description`, `access` and `date`. The root of `Google Фото` also holds `названия-воспоминаний-созданные-пользователем.json`, a list of titles, which is neither an album nor a sidecar.
   - **Albums and year folders.** A photo in an album is also in its year folder, byte for byte (356 such files). The two JSONs differ in `url`, `creationTime`, `imageViews` and `sharedAlbumComments`, which only the album's copy has; `photoTakenTime`, `description` and `favorited` agree.
   - **Dates.** A Lenovo photo has EXIF `13:58:10` with no offset and `photoTakenTime` `10:58:10Z`, three hours apart; a Canon photo with `+03:00` matches its `photoTakenTime` exactly. This confirms the date rule.
   - **Not seen.** `geoDataExif` is in no JSON and every `geoData` is 0,0, so the location rule is unchecked. `archived` and `trashed` do not appear, and `favorited` appears only when true. No name has a `(1)` or a cut suffix, and the longest name is 52 characters, so those rules remain reports from other projects.

   A second export on 2026-11-15: one album of the same account, with an iPhone Live Photo (`IMG_0022.HEIC` and `IMG_0022.mov`), a phone JPEG with GPS and three 4K MP4 videos, uploaded through the web, with a location added to the Live Photo in Google Photos.
   - **Live Photos.** The photo and the video each have a JSON of their own, with the same `photoTakenTime`; only the photo got the location. Both still carry the same `ContentIdentifier`, so pairing works as for any upload.
   - **Files are not always the originals.** The MOV and the MP4 files are byte for byte the uploaded ones. The HEIC came back as a JPEG under the name `IMG_0022.HEIC`, at the same size, with EXIF and the Apple maker note kept, and the JPEG came back recompressed (1.5 MB instead of 3.9 MB, same 4000x3000 and EXIF). The account uploads in "Storage saver" quality, which explains it; an account on "Original quality" should get its photos back unchanged. Ingest detects types by content, so the name does not matter, but such a photo does not match a copy of the original already in the library by hash.
   - **Locations.** A location added in Google Photos to a photo without GPS is in `geoData`, with a non-zero `latitudeSpan` and no `geoDataExif`. A photo with GPS has `geoDataExif` equal to `geoData`. A video whose file has GPS (QuickTime `GPSCoordinates`) got `geoData` 0,0 and no `geoDataExif`, so Google did not read it, and 0,0 must not clear the file's location.
   - **Dates.** A JPEG with EXIF `08:30:14` and no offset has `photoTakenTime` `04:30:14Z`, four hours apart (Tbilisi): the same rule again.
   - **Still not seen.** A screenshot, `(1)` and cut names. The album's file has `access: protected`.

   Two more exports on 2026-11-15, after one photo of an album was archived and another moved to the trash:
   - **Archive.** The archived photo stays in its album's folder, its JSON there has `"archived": true`, and it is also in a folder of its own, `Отправить в архив` (the account's word for "Archive"), with the same flag. The folder has no album file, so the album rule leaves it out.
   - **Trash.** The trashed photo left its album's folder and is only in `Корзина` ("Trash"), with `"trashed": true` and no `googlePhotosOrigin`.
   - Both flags, like `favorited`, appear only when true. The import reads the flags and not the names of these folders, which depend on the language.
1. **Archives and resuming.** A Takeout import is a kind of scan the administrator chooses in the scan form (decided on 2026-11-15); a plain folder scan opens no archives and skips `*.supplemental-metadata.json` without a report, as it does `.aae`. The job lists the parts (`.zip`, `.tgz`, `.tar.gz`) and the loose files of an unpacked export, waits for them to stop changing as a folder scan does, and reads them in order. A folder may hold several exports, as a Downloads folder does: parts are grouped by the time in their name (`takeout-20261115T073434Z-1-001.zip`), an unpacked `Takeout` folder is an export of its own, and an entry is known by its export and its path in it, as the same path can hold different JSON in two exports. Every JSON file is kept in the import's tables with its path, and every photo with the path it came from and its photo, duplicates included, so that albums in step 4 find each copy.
   A `.zip` entry is opened twice, once to hash it and once to store it, so a file the library has is not written again; a `.tar` entry has no random access and is written to a temporary file while it is hashed. A `.zip` part continues from the next entry after a pause or a restart. A `.tgz` part is read in long slices, as finding an entry means unpacking everything before it: a slice that ends in the middle reads the part again from its start, skipping the entries done.
2. **Matching.** Once every part is read, the run goes to `matching` and matches each JSON to its file, within one export and one folder. A JSON of a photo is told from that of an album by `photoTakenTime`. The name of the JSON varies: `IMG_1.jpg.supplemental-metadata.json`, the suffix cut short (`.supplemental.json`, `.supplementa.json` and so on) when the name is long, file names themselves cut at 47 characters, and a `(1)` for repeated names in more than one place in the name. So the match tries, in order: the whole name; the `title` inside the JSON with the `(n)` of both names; a `title` the file's name was cut from; the file's name followed by a cut suffix or none, for JSON without a title. A candidate that is not the only one is not taken. Edited copies are matched to their originals in the same folder, among the files still without a JSON after all other matching: the last `-` part of the name is dropped, before or after its `(n)`, and the original must be in the same folder with the same extension. No list of words is needed. The check of the same EXIF date moves to step 3, the first to use the pair: an edited copy takes the original's metadata only when processing has read the same date from both, and the matching, which runs before processing, records the pair as a candidate. Each file keeps the path of its JSON or its original in `takeout_entries`, and the run counts edited copies, files without JSON and JSON without files.
3. **Metadata.** `imported_metadata` keeps the whole matched JSON of each photo, with `photoTakenTime` and `geoData` read out of it. When a photo is in several exports, as when the owner exports again after a change, the newest export's JSON wins, by the time in the names of its parts; an unpacked folder counts as older than any export (decided on 2026-11-15). A photo's own JSON comes before its original's. One function in `jobs` works out the date and the location by the rules above, from the stored EXIF and this table: processing calls it after each photo and the matching after it has saved the metadata, so it does not matter which comes first. The date goes into `taken_at` and `sort_at`; a location goes into `imported_latitude` and `imported_longitude` of `photos`, which the viewer shows when the EXIF has none. An edited copy takes its original's metadata only when processing has read the same EXIF date from both. A photo already in the library, matched by its hash, gets the metadata too. Keeping the JSON lets the later steps fill descriptions, favorites, the archive and versions by a job, as `backfill_motion` does, after the export is deleted.
4. **Albums.** An album of one owner is known by its title, so an album that is in several exports, or imported again, is one album (decided on 2026-11-15). A folder that holds a JSON other than a sidecar, with a `title`, becomes an album with that title. The file's name depends on the language of the account (`metadata.json`, `метаданные.json`), so it is not looked up by name. Year folders such as "Photos from 2019", whose name depends on the language too, have no such file and are not albums. Other JSON files outside albums, such as the list of memory titles in the root, are skipped and not counted as JSON without files. A file in both places is stored once and added to the album; comments in `sharedAlbumComments` are on the album's copy only.

   How it is built (reviewed and decided on 2026-11-15):
   - The matching makes the albums, in the transaction that records the matches, so a run that stops and resumes makes them again with the same result. An album file is a JSON entry with no `photoTakenTime` and a `title` that is a non-empty string, in a folder right under the product folder (`Takeout/Google Фото/<album>/метаданные.json`). In the real exports the list of memory titles lies one level higher and its `title` is a list, so either check leaves it out. An unpacked export keeps `Takeout/` at the start of its paths, so the depth is the same there. A folder with more than one such file is not an album, as a candidate that is not the only one is not taken elsewhere.
   - The title is cleaned as a name typed in the interface is: spaces trimmed, control characters replaced by spaces, at most 200 characters. Titles are gathered from every export of the run first, so two exports with one title fill one album. The album is the owner's album whose name is the title, the oldest one if there are several, or a new one, made one title at a time in Go. The JSON's `description`, `access` and `date` are not used: albums have no description, and Google's sharing says nothing about who may see the album here, so it stays private to its owner.
   - Every media file of the album's folder whose outcome is `added`, `duplicate` or `in_trash`, with a photo of the owner that is not purged, is added, with nothing added twice. The scan form has a choice for photos in the owner's trash (decided on 2026-11-15): leave them out of the album, which is the default, add them, or add them and restore them; only photos of albums are restored, and the run counts them. An album with nothing to add is made empty, as in Google Photos. Both an edited copy and its original are added until the versions step hides the original. A Live Photo video is added like any file; the album hides it as it hides every paired video.
   - The run counts the albums it filled, created or found, and the scan's summary shows the number.
   - Album titles are compared exactly, so "Trip" and "trip" are two albums. A photo the owner removed from an album comes back when the export is imported again, as the album is found by its title.
   - Checked on 2026-11-15 on the development stack with six real exports of one account, after one photo of an album was put in the owner's trash, with "add and restore": 4 albums, with 194, 160, 2 and 6 photos, the numbers of distinct files in their folders across all exports; the photo came back from the trash; the archived photo is in its album; year folders, the archive and the trash made no albums. The photo the owner moved to the trash in Google is in its album too, as older exports still had it there: albums are the union of every export. Step 6d moves such a photo to the trash, where the album hides it, when the same run added it to the library; these photos were added by earlier runs, so they stay.
   - Tests: the matching of a small export with an album, the year folder and the list of memory titles; an album already in the library with the same title; a second run that adds nothing; a photo in the trash with each of the three choices.
5. **Versions.** A link from the original to the edited copy, the lists and counts that leave the hidden version out, the trash, albums and shares that move both, and the switch in the viewer.

   How it is built (decided on 2026-11-17):
   - **A table of links.** `photo_links (hidden_id, shown_id, kind)`: `hidden_id` is the primary key, so a file is hidden under one photo only; both ends reference `photos` with `ON DELETE CASCADE`; `shown_id` has an index, as the viewer asks for the links of a photo. `kind` is `text` with a `CHECK` (`live`, `edited`), an enumeration in Go and TypeScript; a PostgreSQL `enum` is not used, as a value added to it cannot be used in the transaction that adds it. A photo has at most one `live` link under it, by a partial unique index. A separate table was chosen over a column on `photos` because later links, such as duplicates, need not hide anything, and a photo may have several versions of different kinds: a RAW, an edited copy and a Live Photo video. The migration moves the pairs of `live_photo_id` into the table and drops the column.
   - **Chains.** Links may chain: the video of a Live Photo stays under its photo when that photo, an original, is hidden under its edited copy. The trash, restoring and purging follow the links down, with a recursive query; a link never points up to a photo above it.
   - **Lists.** Every list, count, album cover, search and embedding leaves out a hidden photo with `NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id)` in place of `live_photo_id IS NULL`. It is a lookup by primary key for each row; whether the timeline stays as fast is to be checked with `EXPLAIN ANALYZE` on a large library.
   - **Access.** Only the owner, and an administrator, open a hidden photo itself: an edit is often made to crop or hide something, so the original of an edited copy is not shown to those the copy is shared with (decided on 2026-11-17). Others see a version only through the shown photo, as they play the video of a Live Photo through its photo. The check stays in `GetVisiblePhoto`; `photo_visible_to` is not changed, as search calls it for every row. The trash and restoring move the whole chain, and a purge removes it.
   - **Edited copies.** `jobs.LinkVersions` links the edited copies an import recorded in `imported_metadata.original_id`: when both photos are processed, of one owner, out of the trash, and have the same EXIF date, as for their metadata in step 3; the edited copy is not hidden under anything and the original has no edited copy yet. It runs after the matching of a Takeout scan, after the processing of each photo, after restoring photos, and in the `pair_live_photos` job at every start and once a day, rather than as a job of its own. When a link is made, the shown photo takes over what the original had, so that nobody loses the photo (decided on 2026-11-17): its albums, the album covers it was, its direct shares, `visibility = 'all'` and its tags. Both move `updated_at`, so that open pages drop the original.
   - **Live Photos and edited copies.** The video of a Live Photo belongs to the original, and the edited copy shown above it plays that video as its motion, as Apple Photos does (decided on 2026-11-17). An edited copy may keep the `ContentIdentifier` of its original, and pairing may run before the matching records the copy, so the rule does not depend on the order: pairing does not choose a recorded edited copy as the photo of a video, and linking moves a video already paired with the copy to the original when the original has none. The motion of the shown copy, its `has_motion` and its H.264 copy come from the original's video, or from the original's own motion if it is a motion photo.
   - **Uploads.** A file the owner has that is hidden, uploaded again, is answered with the photo shown at the top of its chain, as the video of a Live Photo is now.
   - **API.** `GET /photos/{id}`, which the viewer loads, carries `versions`, the links right under the photo with their kind, only for its owner; list items stay as they are. Events carry `hiddenUnder` with the kind, so that pages drop a photo that became hidden; `livePhotoId` goes. The previews, original and details of a hidden photo come from its own address.
   - **Naming.** The query `DeletePhotoLinks`, which removes a purged photo from albums, tags and shares, becomes `DeletePhotoMemberships`, so that it is not confused with the table.
   - **Viewer.** Each kind the interface knows has a control of its own: `live` keeps the motion button, `edited` gets "Show original", for the owner only, which switches the image, the details and the download to the original and back. Kinds the interface does not know are not shown.
   - Not in this step: unlinking a version by hand, and choosing which version is shown.
6. **Descriptions, favorites, archive.** Schema, API and interface for each, filled from `description`, `favorited` and `archived` in the JSON. Items with `trashed` go to the trash, with the date of the import as the date of deletion.

   Plan (decided on 2026-11-17), four changes in this order, each released on its own:
   - **6a. Descriptions.** `photos.description`, text, empty by default, at most 2000 characters, with spaces trimmed at both ends, `\r\n` turned into `\n`, line breaks kept and other control characters replaced by spaces. Everyone who can see the photo sees its description, as in Google Photos, in the viewer's details; only the owner edits it, with a pencil button that opens an `AppDialog` with a field of several lines, through `PATCH /photos/{id}`, which moves `updated_at` so that open pages get it. An import fills the description of a photo that has none from a non-empty `description` string in its newest JSON; it never replaces a description, so the owner's edits stay. When an original is hidden under its edited copy, the copy takes the original's description if it has none. The migration fills the descriptions of photos imported before it from `imported_metadata`, so no export is needed again. Searching by description stays for later.
   - **6b. Favorites.** `photo_favorites (user_id, photo_id, created_at)`, one row per user and photo, removed with either and when the photo is purged (`DeletePhotoMemberships`). A user marks any photo they can see, and only that user sees the mark. The viewer has a star button; the selection bar has "Add to favorites" and "Remove from favorites"; a "Favorites" page in the menu lists the user's favorites, their own photos and others' they can see, newest first, through a `favorite` filter of the timeline queries. `GET /photos/{id}` tells whether the photo is the viewer's favorite, and the viewer loads it for every user, not only the owner; list items do not carry it, so the lists stay as they are. A mark is the user's own, so it moves no `updated_at` and sends no event: the page where the user acted updates itself, as trashing removes a photo, and other open tabs catch up on reload. An import marks the photos whose newest JSON has `"favorited": true` as favorites of the import's owner, on the photo shown at the top of their chain. Linking a version moves every user's favorite from the original to the copy. The migration marks those imported before it, on the photo at the top of their chain.
   - **6c. Archive.** `photo_archive (user_id, photo_id, created_at)`, each user's own, on any photo the user can see, removed with the photo as favorites are. An archived photo leaves that user's timeline, its month counts and facets, and stays in albums, search, "Shared with me" and similar photos. An "Archive" page in the menu lists it through an `archived` filter of the timeline queries. The condition does not go into the WHERE block the timeline queries share as it is: `ListTimeline`, `CountTimelineMonths`, `ListCameras` and `ListLenses` leave out the user's archived photos only when there is no `album`, `favorite` or `archived` filter, so album pages and the Favorites page keep archived photos, as Google does, while the timeline filtered by a tag leaves them out like the plain timeline. Archiving, like a favorite, sends no event. The viewer and the selection bar archive and unarchive. An import archives the photos whose newest JSON has `"archived": true` for the import's owner; linking moves archive rows to the copy, as for favorites; the migration archives those imported before it, on the photo at the top of their chain.
   - **6d. Trash.** At the end of the matching, after `makeAlbums`, the photos that the run added to the library, with an entry whose outcome is `added`, and whose newest JSON has `"trashed": true`, go to the trash with the time the run started as their date of deletion, with their chain, as `TrashPhotos` moves it. A hidden file acts on the photo shown at the top of its chain, and a photo already in the trash keeps its date. So a photo that "add and restore" brought back for an album but that Google trashed ends in the trash, where its album hides it. A photo the library already had is never moved to the trash by an import, so a photo the owner restored stays restored when the export is imported again. The migration does nothing for earlier imports.
   - Importing an export again marks favorites and the archive again, as it adds photos to albums again: a mark the owner took off comes back.
   - The real exports have 5 descriptions (the longest 16 characters, none on several lines), 3 favorites, 1 archived and 1 trashed photo among 486 imported photos: the numbers to check each change against on the development stack.
   - The browser test gets a short step for the Favorites and the Archive pages in 6b and 6c, as they extend the main path.
7. **Tests.** A small Takeout export in `testdata`, made from the real names of step 0, with cut names, repeated names, an edited copy, an album, a photo in two parts and a restart in the middle of a `.tgz`, read as a folder, a `.zip` and a `.tgz`. Then a whole real export, recording here what it showed.
   - [x] `TestTakeoutWholeExport` in `internal/scan/export_test.go`, added on 2026-11-18. The export is built in memory, as in the other Takeout tests, rather than kept as files in `testdata` (decided on 2026-11-18): two parts of one export, with the photos in the first and most of their JSON in the second, a suffix and a file name cut short, two files of one name told apart by `(1)`, an edited copy, and an album whose file and copy of a photo are in the second part. It is read as two `.zip` parts, as two `.tgz` parts with a new service after the first batch, as after a restart, and unpacked into one folder, and each form must give the same matches, metadata and album. Giving the second part the time of another export makes the test fail, as its JSON are then matched apart from their photos.
   - [x] A whole real export imported on the NAS for a new owner, on 2026-11-18: the same six exports, the same part downloaded twice among them, with the defaults. The first run read nothing, as the copied parts were not readable by `apps`, and said only "Finished" with 6 problems; the import page now shows such a run as failed, and one with some failed files as finished with errors, and the details of a run with "permission denied" explain the permissions. The second run took under 2 minutes for 2,333 entries: 486 photos added, 711 duplicates, 1 page that is not a photo, 1,135 JSON files with no photo without JSON and no JSON without photo, 70 entries of edited copies, counted once per entry, of 65 distinct ones, 4 albums and 1 photo moved to the trash, with no problems. Once processed, the timeline showed 418 photos: 486 less the photo in the trash, the archived one, the video of the Live Photo and the 65 originals hidden under their edited copies, every one linked. Descriptions (3), favorites (2), the archive (1) and the trash (1) match the distinct photos of the exports; the 5 descriptions and 3 favorites noted in step 6 counted a photo once per JSON. The albums have 5, 194, 157 and 1 photos, against 6, 194, 160 and 2 on the development stack before versions: the Live Photo video, 3 originals under their edited copies and the photo Google trashed are hidden
   - While the NAS processed the import, the administrator's "All photos" with the new owner chosen showed the processed photos and empty places for the rest, with no progress, until the page was loaded again: the photos still being processed were left out of the timeline but counted in "All photos". They are left out there too now, and from the photo counts of albums. As the events carry the user's own photos only, the page reads its month counts again every 10 seconds and loads the months that changed, so another owner's photos appear as they are processed
   - [x] The timeline speed on a large library, checked on 2026-11-18 with `EXPLAIN (ANALYZE, BUFFERS)` of the generated `ListTimeline` and `CountTimelineMonths` in a throwaway test on a Mac with an M5 Pro, in the test container: 120,000 synthetic photos over ten years, 100,000 of one owner and 20,000 of another shared with all, 20,000 hidden under another photo, 2,000 archived and 1,000 being processed. The first page of 200 takes 0.4 ms, and 0.5 ms with shared photos: the index on the timeline order is read until the page is full, with the `photo_links` check a lookup by primary key for each of about 250 rows. The month counts take 160 ms, and 125 ms with shared photos, reading every photo of the owner; the anti join on `photo_links` adds about 1 ms to them. The NAS has no library this large, so its own time is not measured

Steps 0 to 4 make a working import, released on their own. Versions come next, and descriptions, favorites and the archive each as a change of its own.

### iCloud

**Status:** plan reviewed and drafted on 2026-11-22; the hidden and deleted choices are decided. Waiting for a real export (step 0): the owner of the library requests the copy at privacy.apple.com, which Apple prepares in a few days.

The source is the copy of the data that Apple prepares at privacy.apple.com (decided on 2026-11-15, see above). The WebDAV upload from an iPhone already brings new photos in (checked on 2026-11-22), so the import is for the history: what a library of files does not say, such as favorites, hidden and deleted photos, albums and the dates Apple keeps. If only the files are needed, a plain folder scan of the unpacked parts already imports them.

What the format is said to hold, from reports of other projects and not yet seen by us: parts of the copy are `.zip` files holding the photos and videos, `Photo Details.csv` (`imgName`, `fileChecksum`, `favorite`, `hidden`, `deleted`, `originalCreationDate`, `importDate`) and `Albums/*.csv`. The names of files and parts, the format and time zone of `originalCreationDate`, how edited copies and Live Photos are named, what `fileChecksum` is, and whether captions and locations survive are all unknown until step 0.

Plan, to be corrected by step 0:

0. **A real export first**, as for Takeout. Whether privacy.apple.com can export a part of a library at all is not known: it may offer only the whole iCloud Photos category, with the size of the parts as the one choice, and then a small library of a test Apple ID with a Live Photo, an edited photo, a hidden one, a deleted one and a favorite is the sample. Whether shared albums are a category of their own is checked too. Written down here: the names of the parts, and whether they carry a time like Takeout's, since grouping parts into exports and "the newest export wins" both depend on it; where the CSV files are, and whether every part has its own; the date format and zone; whether an edited copy has a row of its own; whether the Live Photo's photo and video share a name and `ContentIdentifier`; what `fileChecksum` is (compared with the SHA-256 of the file); whether `hidden` and `deleted` photos are in the parts; whether `originalCreationDate` is a true instant or a local clock time labelled GMT, checked against files whose EXIF date has an offset; whether the files are the originals; and what the Albums files hold.
1. **A second kind of scan.** The scan form already chooses a Takeout import; it gets "iCloud" next to it. `import_runs.kind` has a `CHECK` of `folder` and `takeout` (migration 00023), so a migration widens it and `scan.go` gets a `KindICloud`. Reading parts, resuming, hashing, duplicates and `takeout_entries` stay as they are; what changes is how parts are grouped into exports and which entries are metadata.
2. **Matching.** Each row of `Photo Details.csv` is matched to its file by name within one export, and by `fileChecksum` where a name repeats. The result goes into the tables Takeout fills (`imported_metadata`: date, favorite, archived, trashed), so dates, favorites, the archive, the trash and linking edited copies work from one place for both services, and the "newest export wins" rule stays if the parts' names say when they were made; if they carry only a part number, a folder holds one export, and a second one is told apart some other way.
3. **Rules to decide on the real data:**
   - `favorite` marks a favorite of the import's owner, as Takeout does.
   - `hidden` goes to the archive (decided on 2026-11-22), the nearest thing to Apple's Hidden album, though not as private: an archived photo here still shows in albums, favorites, search and shares, so a hidden photo that must stay unseen by others is not shared by hand. The other choices were the trash, leaving hidden photos out, and importing them as ordinary photos.
   - `deleted` goes to the trash (decided on 2026-11-22), with the date of the run as the date of deletion, only for photos the run added, as in 6d.
   - `originalCreationDate` fills a date the file lacks or has without an offset by the Takeout rule, only if step 0 shows that it is a true instant.
   - Photos other people added to a shared album: Takeout imports them for the owner of the import; iCloud needs its own decision once step 0 shows whether they are in the copy.
   - Albums from `Albums/*.csv` by their name, as Takeout albums are made by their title.
4. **Edited copies and Live Photos.** If an edited copy is a file of its own, it is linked to its original as `edited`, with the same EXIF date check; Live Photos are paired by `ContentIdentifier` as now.
5. **Tests.** A small export built in memory from the real names, read as `.zip` parts and unpacked, as `TestTakeoutWholeExport` does; a whole real export on the NAS.

## 11. Grid tile size

**Status:** done.

Before this improvement tiles were 200 CSS pixels in both grid modes, a constant in `lib/timeline.ts`. Rows that keep each photo's shape closed as soon as they overflowed the width, so a row was never taller than 200 and usually a little shorter, on a phone too. Squares aimed at 200, or 130 on a grid narrower than 600. The grid preview size on the administration page sets only the resolution of the preview files, which decides how sharp the tiles are, not their size.

Decided on 2026-11-15:

- One setting drives both modes: a size of small, medium or large, chosen in the profile and stored per user in the database, next to the switch for squares. The default is medium.
- On a grid 600 pixels wide or more the levels aim at 150, 200 and 280 CSS pixels: the height of a row that keeps each photo's shape, and the side of a square. Medium is what a wide grid shows now.
- On a narrower grid the levels give 4, 3 and 2 squares in a row, and rows that keep each photo's shape aim at the side of those squares. This changes the phone grid: medium rows become about 120 pixels tall instead of up to 200, the same as the squares, and a grid between 500 and 600 pixels gets 3 squares instead of 4.
- A row that keeps each photo's shape breaks where its height comes closest to the target, before or after the photo that overflows, so rows are a little taller or shorter than the target instead of never taller.
- The range is limited so that tiles stay sharp, rather than warning about blurry ones: the largest tile is about 400 CSS pixels, which the largest grid preview, 800, covers on a 2× screen.
- `GET /settings/grid` goes: nothing has read it since squares stopped depending on the grid preview size.

Work:

1. Backend. A migration adds `users.grid_size` (`small`, `medium`, `large`, default `medium`, with a check). `PATCH /me` takes `gridSize` and checks it before any write, as it does `language`, so an invalid request changes nothing. The OpenAPI user gets it as an enum in its required fields. The comment in `00012_grid_squares.sql` that says the size comes from the grid preview size is edited. `GET /settings/grid` goes with its handler, route, OpenAPI path and test.
2. `lib/justify.ts`. When a photo overflows the row, compare the height with it and without it and take the one closer to the target by ratio. There is no choice when the photo is the first in its row, and a photo pushed to the next row is checked again at once, since a panorama may overflow alone. A row is at most 1.4 times the target, so a panorama after a single photo does not make a row a thousand pixels tall; the last row of a month keeps the target height.
3. `lib/timeline.ts` and `PhotoGrid.vue`. The target comes from the level and the width instead of `TARGET_HEIGHT` and `squareSide`: in `rowsOf` and its cache key, `rowHeight`, `estimate` and `--row-height`.
4. Profile. A three-button toggle inside `AppFormGroup`, labelled above, under the squares switch, with English and Russian strings. The administration hint of the grid preview size says that it controls sharpness, not tile size: about 200 × the screen density for medium tiles and 280 × the density for large ones; after raising it, `render-grid` remakes the previews of existing photos.
5. Checks. The API tests cover the `gridSize` round trip and the rejection of an unknown value. The browser flow checks that large squares are wider than medium ones. The break choice of `justify` is checked with a throwaway script in the scratchpad, not a committed test. `docs/architecture.md` updates the "Grid tiles" and "Grid preview size" rows and the `users` table.

## 12. Upload into an album, and whole folders

**Status:** done and merged into `master` on 2026-11-18, checked on the development stack with folders dropped and chosen. Still to check: the hidden "Choose folder" on an iPhone and an Android phone.

Uploading from the browser takes single files and puts them in the library only; adding them to an album is a second step. Decided on 2026-11-18: the album is chosen when uploading, and whole folders are uploaded from the browser, by the picker and by dragging. WebDAV already takes folders, and a WebDAV folder can be linked to an album.

Plan, three changes in this order, merged in one commit:

1. **An album for an upload.** `POST /photos` takes an optional `album` query parameter, as the multipart body streams the file and a form field would have to come before it. The album must be the uploader's own, checked before the file is read, with 404 otherwise. After ingest the photo is added with `AddPhotosToAlbum`, duplicates and photos restored from the trash included, as a WebDAV album does. A duplicate of a hidden file already answers with the photo shown at the top of its chain, so that photo goes into the album. A Live Photo video uploaded before its photo is paired later, in processing, so it enters the album and the album hides it once paired, as for WebDAV. OpenAPI and backend tests: an upload into an own album, a duplicate added to it, someone else's album refused without a photo created.
2. **The upload dialog.** Upload in the app bar, and `pickUploadsKey` from the empty timeline, open an `AppDialog` instead of the file picker. It has an album field inside `AppFormGroup`, empty on every opening, which means the library only. The field lists the user's own albums and also takes the name of a new album, as "Add to album" does (decided on 2026-11-18): the album is created once the files are chosen, before they are sent, so that the picker opens within the user's click. The field is an outlined `v-combobox`, as `AppAutocomplete` takes no new values. The dialog has the buttons "Choose files" and "Choose folder", which click the hidden inputs synchronously so that the browser keeps the user's gesture. The album is taken when the button is clicked and travels with the files; files that come any other way have no album. Choosing closes the dialog and starts the upload. The album page gets "Upload to album" in its ⋮ menu, and its empty state an action of the same kind, opening the same dialog with the album filled in. The upload queue carries the album of each file, so uploads into different albums can run together, and the panel names the album. A 404 for an album, deleted while its files wait, is not retried, and the rest of that album's queue fails with it without being sent, so that "Retry failed" can send them again. `merge` places an uploaded photo in the open list when it is the album the photo went into with no other filter, as it does for the whole library, and the album page reads the album again, for its count and cover, at most once a second while files land in it. Dropping files on the timeline still uploads them into the library with no dialog (decided on 2026-11-18); dropping them on an album page the user owns uploads them into that album. The hidden inputs stay in `App.vue` and get a `data-testid` each, as a second input would make `input[type=file]` in the browser test match two; the test uploads into an album through the dialog.
3. **Folders.** "Choose folder" clicks a second hidden input with `webkitdirectory`, which Chrome, Firefox and desktop Safari support; on iOS and Android, where it does not pick folders, the button is hidden, judged by the user agent, which is to be checked on real phones. A folder dropped on the timeline or an album page is read through `webkitGetAsEntry`, called for every item inside the `drop` handler before anything is awaited, walking subfolders and calling `readEntries` until it returns nothing, as it gives at most 100 entries at a time. When the drop has entries, `dataTransfer.files` is not used, as a browser may list a folder there as an empty file. Files inside a folder, chosen or dropped, are filtered by extension, ignoring case, so `.aae` and Takeout JSON do not show up as failures; the panel says how many files were skipped and lists their paths on request (added on 2026-11-18, as a count alone did not say what was left out). Each line of the panel is a line of its own, so that none is cut off. Hidden files and folders, such as `.DS_Store` and the `._` files macOS writes next to each photo on other volumes, are left out without being counted, as listing them was only noise (2026-11-18). The extensions in `lib/uploadFiles.ts` also make the picker's `accept`, and cover what `ingest` detects. Files chosen or dropped one by one go to the server unfiltered, as it tells a file by its content. Folder names do not make albums, as for WebDAV.

## 13. Public links to albums

**Status:** built on 2026-11-25, with backend tests (`internal/api/links_test.go`) and a step in the browser test. Not checked through a real tunnel from outside the home network. Decided on 2026-12-02: the check is made on the public demo, which is behind a Cloudflare Tunnel, so the home server is not opened to the internet; links had only been opened at home. The demo serves the whole application, so the path filter of a tunnel is not part of this check.

The owner of an album makes a link that opens it without an account, to show photos to people who do not use the server. Today sharing between users is described under [sharing](architecture.md#decisions); a public link is a separate way in that never gives a visitor a user.

Decided on 2026-11-25 (the answers to the open questions, from the defaults the user accepted):
- **Albums only**, not single photos. A photo goes into an album first.
- **Expiry and a password are optional.** An expiry is 1 to 365 days; a password is at least 8 characters, kept as an argon2id hash, and is given once per link (a signed cookie for that link's path, 12 hours).
- **No originals.** A visitor gets the grid and viewer previews, which carry no EXIF, and the video that plays (its H.264 copy when there is one, else the file; a video file does keep its container metadata; changed on 2026-12-03, see [34](#34-videos-without-metadata-and-a-choice-of-download), so that a video plays without it). The list holds the id, the kind, the size, the date taken and the duration: no name, camera or place. A motion photo shows as its still.
- **Places are not shown**, whatever the administrator's setting for signed-in users.
- **Where it is served.** The page is `/s/<token>`, the API is `/api/v1/public/<token>/...`, apart from the rest, so a tunnel or proxy can open only those and the static files. `docs/deployment.md` has a Cloudflare Tunnel example. The link is built from `PUBLIC_URL`; without it the interface completes the path with the address it is opened at and says that may not work from outside.
- **Limits.** Wrong passwords slow down per link (`auth.Limiter`, keyed by the token), not per address. A rate limit for visitors in general is left to the proxy. Previews are `Cache-Control: private`, so a CDN does not keep what a revoked link showed.

How it is kept: the table `album_links` (migration 00041) holds the token itself, not a hash, so that the owner sees a link again later; reading the database already gives access to everything else a link shows. An unknown, expired or revoked token, a deleted album and a disabled owner all answer 404. A link works while its owner is active, and a photo that leaves the album, goes to the trash or is hidden under another one (a RAW under its JPEG) leaves the link with it.

Not done: a way for a visitor to download the whole album or one original (the default is off, and no setting turns it on), a view count, editing a link's expiry or password after it is made (revoke and make another), and the check on the demo.

## 14. Memories: on this day

**Status:** done on 2026-11-22, released in 0.2.0. The strip above the timeline and the Memories page work, with a backend test (`memories_test.go`) and a step in the browser test, whose page clock stands on 1 June 2026 so that the video taken on 1 June 2024 is "2 years ago".

Photos taken on the same day in earlier years, shown without the user asking. The date filter cannot do this: it selects one continuous range, while memories take one day from every earlier year. It needs no ML, only `sort_at`. Immich and Nextcloud Memories put a strip of "N years ago" cards above the timeline; Google Photos adds curated trips and people on top, which needs ML and is left out.

Decided on 2026-11-22:

- **Where:** a strip of cards above the timeline, one per earlier year, and a page of its own (`/memories`) that the strip and the menu open. The strip is hidden when there is nothing to show, so an empty library or a day with nothing does not take height from the photos.
- **Whose photos:** the user's own photos and those shared with them, as the timeline with "include shared" does, without the user's archived photos, the trash and hidden versions (the same WHERE block as `ListTimeline`).
- **A day with nothing:** per year, only the exact day if it has photos; otherwise the closest day within 3 days before or after that has some, and its card says "around 22 Nov 2023" instead of "22 Nov 2023". A year with nothing in the window has no card.
- **Which day a photo is on:** its `sort_at` in the viewer's time zone, as the timeline's month counts do, so a card's date always matches the day the photo shows under on the timeline. The database does not record whether a date came with an offset, and a date without one is read as UTC, so such a photo taken late in the evening can land on the next day in a time zone east of UTC. Fixing that is a matter for the dates themselves, not for memories.

Plan:

1. API: `GET /photos/memories?tz=<IANA zone>&date=YYYY-MM-DD` (`date` optional, today in `tz` by default, so tests can fix it). It returns years, newest first, each with its day and its photos, at most 60 photos per year. The current year is left out.
2. SQL: `ListMemories` in `photos.sql`, with the same WHERE block as `ListTimeline` (`with_shared` always on, archived left out), except `status = 'ready'`, as a card needs a preview. A condition on the local date of each row would scan the whole library and could not use `photos_timeline_idx`, so Go computes the windows: for each year from the earliest photo (a cheap `MIN(sort_at)`) to the year before the current one, the days `date−3 … date+3` in the viewer's zone as instants, and passes them as `from[]` and `to[]` arrays joined with `unnest`. Windows across New Year need no special case. Go's `time.Date` moves 29 February of a non-leap year to 1 March, so the day is clamped to 28 February explicitly. Go then picks, per year, the exact day, or else the closest day that has photos.
3. OpenAPI, then `make sqlc` and `make api-types`; a store `memories` (Pinia) next to `photos.ts`.
4. Strip: `PhotoBrowser`'s `toolbar` and `header` slots sit above `.content`, which holds the scroller, so the strip goes outside the scroller as a row of fixed height and the grid's computed coordinates, scroll bar and scrubber are untouched (the grid measures its own container). It shows only when no filter is set and there is something to show. Cards have a cover photo, "N years ago" and the date. The page `MemoriesView.vue` has an `AppPageHeader` and a section per year; a photo opens the viewer with the year's photos as its sequence.
5. Strings in all ten language files; a backend test (exact day, nearest days, year boundary, 29 February, archived and shared photos, other users' private photos, a year with nothing) and a step in the browser test with photos dated on the fixed day.

Built as planned, with one change: the page reuses `PhotoBrowser` and `PhotoGrid` (so the viewer, selection and bulk actions work), through a `memories` query of the photos store that gives one titled section per year (`Section.title`) and has no scrubber. The browser sends its own date (`lib/today.ts`) with the request.

## 15. Wait for the copy of an HDR video

**Status:** done on 2026-11-19. Still to check: the first play of an HDR video in Firefox on the NAS.

On 2026-11-19 an HDR10 video in H.264 played grey in Firefox on its first play: the browser plays the original, the copy is asked for alongside it, and the viewer does not switch to a copy that arrives while the original plays. The copy, tone mapped, played once the page was reloaded. Decided the same day: the viewer shows the poster and waits for the copy of an HDR video, as it does when the browser cannot play the original.

The interface does not know which videos are HDR: processing finds it with ffprobe and throws it away.

Plan:

1. A migration adds `photos.hdr boolean`, NULL until the video is probed. Processing sets it where it already probes, and a job at every start probes the videos with no value yet, as the motion backfill does; ffprobe reads only the headers.
2. The API returns `hdr` with every photo, in the lists too, as the viewer starts from the list item.
3. The viewer: when a video is HDR and has no copy yet, starting it asks for the copy first and shows the poster with "the copy is being made", then plays the copy. When no copy is coming (copies off, the transcoder unreachable) or it ends `failed` or `not_needed`, the original plays at once.
4. Backend tests for the column and the API field; the browser test is not changed.
5. The "Video copies" row in `docs/architecture.md`.

Decided on 2026-11-19: videos only, not the motion of motion photos and Live Photos, which lasts about 3 seconds and comes from another file. On AMD graphics, which make no HDR copies yet, nothing changes: the first play of an HDR video waits through the failed attempts and then plays the original, as AMD is a test machine only.

## 16. Ten interface languages

**Status:** done on 2026-11-20. Still to check: step 5, the date fields, and the fonts in Chinese, Japanese and Korean in a browser.

The interface in the ten languages most used in software: English, Russian, Simplified Chinese, Spanish, Brazilian Portuguese, German, French, Japanese, Korean and Italian (chosen on 2026-11-20 over the ten with the most speakers, which would bring Hindi, Bengali and Urdu, with no Vuetify locales, and right-to-left Arabic and Urdu).

Plan:

1. The codes are `en`, `ru`, `zh`, `es`, `pt`, `de`, `fr`, `ja`, `ko` and `it`, the primary subtags of browser languages, so the automatic choice keeps matching on them. `zh` is Simplified Chinese and `pt` Brazilian Portuguese; a browser set to Traditional Chinese gets Simplified rather than English.
2. Backend: a migration widens the check on `users.language`, `PATCH /me` accepts the new codes, the OpenAPI enum lists them; the language test sets one of them and refuses a code outside the list.
3. Frontend: a message file per language, typed by `en.ts`; Vuetify's locale and an `Intl` locale for each (`zh-CN`, `pt-BR`, ...). Plural forms come from `Intl.PluralRules` for every language: one form in Chinese, Japanese and Korean, "one | other" in the Western languages, three forms in Russian.
4. Fonts: system fonts for Chinese, Japanese and Korean, as PatternFly leaves them, named per language through `:lang()` so that Japanese text does not take Chinese glyph shapes (chosen over bundling Noto subsets).
5. Check the date fields' masks in Korean, Japanese and Chinese, whose short dates are written `2026. 12. 31.` and `2026/12/31`.
6. Docs: the architecture row, the development guide, the README and the changelog.

## 17. RAW photos from cameras

**Status:** done, released in 0.1.0 on 2026-11-21. Improvement 20 replaced its decode path. Still to check on the NAS: items 2, 3, 4, 6 and 7 of the list below; items 1 and 5 were covered by the run of 20 difficult files in improvement 20.

Raw files from cameras: Nikon NEF and NRW, Canon CR2 and CR3, Sony ARW, Adobe DNG (also from phones, such as Apple ProRAW), Fujifilm RAF, Olympus and OM System ORF, Panasonic RW2, Pentax PEF and Samsung SRW. Today ingest refuses them, and the README says RAW is not supported yet.

What the image already has, checked on 2026-11-20 in `debian:trixie-slim`: Debian's libvips 8.16.1 depends on ImageMagick 7 (`libmagickcore-7.q16-10`), which is built with LibRaw 0.21.4 and lists all the formats above, CR3 included, under its `dng` coder. libvips 8.16 has `magickload` and no LibRaw loader of its own. Debian's ImageMagick policy blocks no coder; it limits a decode to 1 GiB of memory, 2 GiB of disk and 256 megapixels. Nothing has been decoded yet: no RAW sample was at hand. exiftool reads the tags of every RAW format and extracts the JPEG previews cameras embed.

Where it is harder than HEIC:

- **Detection.** NEF, CR2, ARW, DNG, PEF and SRW are TIFF files; only the extension tells them from a plain TIFF, which stays unsupported. CR2 has `CR` at byte 8, ORF starts with `IIRO`, `IIRS` or `MMOR`, RW2 with `IIU`, RAF with `FUJIFILMCCD-RAW`, and CR3 is an `ftyp` file with the brand `crx `. Detection takes the content where it is enough and the TIFF header with the extension for the rest.
- **Decoding.** Opened by file, libvips would see a TIFF and load its first directory, a small preview or raw sensor data, instead of the image. `magickload` has to be called explicitly, which govips does not offer as is, and ImageMagick may sniff the TIFF header too, so a `DNG:` prefix on the path may be needed; LibRaw then finds the real format by content. `media.Dimensions` would quietly return the size of that first directory, so RAW types take another branch in `media`, which also covers the `render-previews` job and command and `imgbench`. Stored width and height must be those after rotation, like the preview's, or the grid distorts them.
- **Look and speed.** LibRaw gives a flat rendering with the camera's white balance and no lens corrections, unlike the camera's JPEG, and a 24 MP file takes seconds and some hundreds of MB of memory to decode. The embedded JPEG is the camera's own rendering and costs almost nothing, but its size depends on the camera and is to be measured in step 1; from what is known, some makers embed a full-size JPEG and others one of about 1600 px, and DNG from phones a small one or none. exiftool names it differently by maker (`JpgFromRaw`, `PreviewImage`, `OtherImage`), so the largest is taken. The extracted JPEG carries no orientation of its own; the RAW's `Orientation` tag applies, while LibRaw rotates the image itself, so the two paths must not rotate twice. LibRaw 0.21.4 may not read the newest encodings, such as Nikon's High Efficiency NEF.
- **The viewer.** No browser shows a RAW file, so the viewer never asks for the original and zooms the preview, as for HEIC outside Safari. Download gives the original.
- **RAW and JPEG pairs.** A camera set to RAW+JPEG writes `DSC_0001.NEF` and `DSC_0001.JPG`. `photo_links` was made with such pairs in mind (see the "Versions" row of the architecture).

Draft plan:

1. A trial on a few CC0 files from raw.pixls.us, one or two per maker and a portrait one, in the runtime image: an explicit `magickload` of a NEF, CR2 and DNG gives the full sensor size, not the first directory; the portrait comes out upright on both paths; the time and peak memory of decodes on the NAS's N150 with the configured number of workers; the sizes of the embedded previews. If `magickload` does not work, the alternative, such as the `libraw-bin` tools, is to be decided. The result decides step 3.
2. Ingest: MIME types such as `image/x-nikon-nef` with their extensions in `storage`, detection as above, the error message, the upload `ACCEPT` list and the extensions in `frontend/src/lib/uploadFiles.ts`, the OpenAPI description. Folder scans and WebDAV follow from ingest.
3. Previews, in this order: the embedded JPEG when its long side reaches the viewer preview size; a decode through `magickload`; the embedded JPEG of any size; otherwise the file is unreadable. A branch by MIME type inside `media`, used by every caller.
4. Viewer: no original for RAW types; the details panel names the format.
5. Pairs: a `raw` kind in `photo_links` (the `CHECK` widened, a partial unique index as for `live`) hides the RAW under its JPEG, matched by owner, base name, `DateTimeOriginal` with sub-seconds, and make and model, not by folder, since cameras and people often keep `RAW/` and `JPG/` apart; the viewer's switch to the original shows the RAW's preview. A job pairs the files already imported. As with other hidden files, the RAW goes into the trash with its JPEG.
6. RAW files already in scanned folders are picked up by the next scan, as scans only count unsupported files; Takeout entries recorded as `unsupported` are checked for a rerun.
7. Tests with small fixtures, the architecture rows, the README, the deployment guide and the changelog.

Decided on 2026-11-20: all the formats above; previews from the embedded JPEG when it is large enough and a LibRaw decode otherwise; RAW and JPEG pairs linked in this improvement, the JPEG shown and the RAW under it.

The implementation uses explicit `magickload` with a `DNG:` prefix. On Debian trixie, the ImageMagick coder handed the portrait DNG’s orientation to libvips as metadata. Both paths now apply the orientation when they make the thumbnail, and a synthetic portrait fixture covers the three preview choices. Direct decoding succeeded for one CC0 sample of every supported format from [raw.pixls.us](https://raw.pixls.us/). On a Ryzen AI 7 350, the trial of 12 files with WebP previews took 2.93 s with one worker, 1.60 s with two and 1.14 s with three. Peak process memory across the run was about 878 MB. The NAS N150 measurements are still pending.

After review on 2026-11-20, only one full decode runs at a time, whatever the number of workers; previews from the embedded JPEG do not wait. A decode that has started cannot be stopped: a job cancelled at shutdown or by its 2-minute timeout returns only when LibRaw finishes.

To check on the NAS (N150). Items 1 and 5 were covered on 2026-11-21 by the NAS run in improvement 20; the others are still open:

1. Memory: import a folder of large RAW files that need a full decode, with the default number of workers. Watch the container's peak memory with `docker stats`; it should stay near one decode, not one per worker. Most current cameras embed a preview at or above the default viewer size of 2048 (Sony since about 2024 a full-size JPEG, Fujifilm GFX 4000x3000), so they take the embedded JPEG path. To force full decodes, set the viewer preview size to its maximum of 4096 in the settings, or strip the previews from a copy with `exiftool -JpgFromRaw= -PreviewImage= -OtherImage=` (this works for ARW, not for RAF, whose preview sits in the RAF header). Measured on 2026-11-21 in the test image (LibRaw 0.21.4, Apple silicon): a 102 MP GFX100S II RAF peaks at about 2.4 GB in 1.3 s, a 61 MP RX1R III ARW without previews at 1.4 GB in 1.0 s, the same ARW from its embedded JPEG at 0.3 GB. Samples come from raw.pixls.us (CC0; downloads redirect, so use `curl -L`).
2. Time: the duration of one full decode of the largest file. It must stay well under the 2-minute processing timeout, and ideally under the 30-second grace period of a shutdown, which a running decode delays.
3. Restart during a decode: stop the app while a large RAW is decoding and check how long it takes to stop, and that the photo is processed again after the start.
4. Embedded JPEG path: the time to process a folder of NEF, CR2, CR3 and RAF files whose preview reaches the viewer size, against a folder of JPEGs of the same count.
5. Formats: one file of each supported format from a real camera, if at hand. Files that LibRaw in the image cannot decode, such as Nikon High Efficiency NEF, should still get a preview from the embedded JPEG, and the log should give LibRaw's reason rather than an empty error.
6. Pairs: a folder scan of a camera card with RAW + JPEG shows only the JPEGs, the viewer switches to the RAW, and the pair goes into the trash and back together. A rescan of a folder scanned by an earlier version picks up the RAW files it skipped.
7. Bulk import of mixed files (photos, videos, RAW): the processing queue should drain at about the same rate as before RAW support, now that photos without a pair no longer take the linking lock.

Found on 2026-11-21 with 20 hard CC0 files from raw.pixls.us, rendered at the default viewer size of 2048 in the test image (LibRaw 0.21.4, Apple silicon, one container per file limited to 4 GB):

- **Memory.** A 177 MP high-resolution shot of a Panasonic S1R II (16288x10848, embedded preview 1920 px) takes a full decode and peaks at 3.9 GB, at the container's limit before the application and the other workers count. With 4 GB the NAS would likely stop the application on such a file, and the job would run it again after the restart. Other full decodes: Sony A7R IV 1.4 GB, Samsung S23 Ultra DNG 1.5 GB, Panasonic S1R 1.1 GB, Sony A7R III 1.0 GB, Pentax K-1 II pixel shift DNG 0.8 GB.
- **Wrong colours without an error.** A Canon R5 II CR3 shot with HDR PQ on has its previews in Canon's own HEIF-like container (`CISZ`), which neither exiftool nor libvips reads, and LibRaw 0.21.4 does not know the camera: the preview comes out with a purple and green cast and the masked border of the sensor (8480x5650 instead of 8192x5464). LibRaw 0.22 knows it.
- **Embedded JPEG refused.** The S23 Ultra's full-size preview fails in libvips on a warning ("2 extraneous bytes before marker"), so the file takes a full decode it did not need.
- **Dimensions.** When the embedded JPEG is the source, the stored size is the JPEG's: 4000x3000 for a 102 MP GFX 100, 3200x2400 for an 80 MP OM-3 high-resolution shot, 4416x2944 for a 40 MP X-T5, as the architecture row says; the details panel shows these sizes.
- **Fine:** Nikon Z6III and Z5II High Efficiency NEF (LibRaw cannot decode them, the full-size embedded JPEG is used), Canon R5 dual pixel and R6 III CR3, 5DS R CR2, Sigma fp L and iPhone 12 Pro DNG, Pixel 8 Pro DNG, Pentax PEF, Samsung NX1 SRW, Fujifilm X-T5 and GFX 100 RAF.

The fixes are improvement 20.

## 18. Lightroom XMP sidecars

**Status:** draft plan of 2026-11-21, not started. Open questions 2 to 4 below are not decided yet. It builds on improvement 19.

Lightroom Classic, with "Automatically write changes into XMP" on, keeps the edits of a proprietary RAW file in a sidecar next to it: `DSC_0001.NEF` gets `DSC_0001.xmp`. DNG and JPEG files get the XMP inside the file instead (other formats unchecked), and virtual copies live only in the catalog. The goal is to read the sidecar and make the RAW's previews from its settings, so the library shows the edited photo.

What a sidecar holds:

- **Metadata:** `xmp:Rating` (0 to 5, −1 for rejected), `xmp:Label` (a color name), `dc:subject` (keywords, flat; `lr:hierarchicalSubject` keeps the hierarchy), `dc:title`, `dc:description`, `tiff:Orientation`.
- **Geometry:** `crs:HasCrop`, `crs:CropTop`, `CropLeft`, `CropBottom` and `CropRight` as fractions of the image before rotation, and `crs:CropAngle` in degrees.
- **Global tone and color, process version 2012 and later:** `Exposure2012` (EV), `WhiteBalance` with `Temperature` and `Tint`, `Contrast2012`, `Highlights2012`, `Shadows2012`, `Whites2012`, `Blacks2012`, `Texture`, `Clarity2012`, `Dehaze`, `Vibrance`, `Saturation`, the parametric and point tone curves, HSL, color grading, the camera profile (`CameraProfile`, such as Adobe Color), sharpening, noise reduction, lens profile corrections.
- **Local edits:** masks (`MaskGroupBasedCorrections`, including AI subject and sky masks), healing and cloning, AI denoise. They refer to Adobe's own processing.

Adobe's rendering is closed, and no open tool applies these settings the way Lightroom does. Darktable imports a part of them on its own import, not from a command line. Adobe offers no library that applies them, checked on 2026-11-21. The Lightroom API, a cloud service of Adobe's Firefly Services, could apply an XMP to an image; it reached end of life on 2026-07-31, and Adobe points its users to the Photoshop API v2. Any cloud service would send the library's originals to Adobe. The DNG SDK (C++) does not read `crs:` settings, but its renderer, `dng_render`, takes a white point (`SetWhiteXY`), an exposure, a shadows level and a tone curve, and applies Adobe's own colour pipeline with the camera profiles a DNG carries. It could run the approximate level below in a separate container, with the application mapping `Temperature`, `Tint` and `Exposure2012` to it. It reads DNG only, and Adobe DNG Converter, which turns a NEF or ARW into DNG, has no Linux version. So the levels are:

1. **Exact:** metadata, orientation, crop and its angle.
2. **Approximate:** exposure, white balance, the five tone sliders, vibrance and saturation, applied by the application to LibRaw's linear output with libvips. White balance from Kelvin and tint needs the camera's color matrix; LibRaw carries Adobe's matrices, so this may come close, to be checked. Profiles, curves, HSL, clarity, dehaze and lens corrections would not be applied, so a strongly edited photo would look visibly different from Lightroom.
3. **Not reproducible:** masks, healing, AI denoise.

The exact Lightroom look comes only from Lightroom itself:

- **Exported JPEG:** exported next to the RAW with the original's file name and all metadata, it pairs with the RAW today (owner, base name, capture time with sub-seconds, make and model). A later export after a new edit is a new file with a new hash, so today it would add a second photo; replacing the pair's JPEG would need a rule.
- **Publish Service:** Lightroom Classic's built-in Hard Drive publish service exports a collection to a folder, and after an edit lists the photo under "Modified Photos to Re-Publish"; one click on Publish exports the changed ones again over the old files. Pointed at the folder the application scans, with the original's file name and all metadata, it keeps the library's JPEG in step with Lightroom's exact look and needs no Adobe engine on the NAS. The application's part is the rule above: a file that replaces one already imported from the same path, with a new hash, replaces that photo's JPEG in its pair rather than adding a photo.
- **DNG with an updated preview:** Lightroom can convert to DNG and, on "Update DNG Previews & Metadata", write a full-size preview of the edit into the file, which the embedded-JPEG path already shows. This changes the Lightroom workflow and the original's hash on every update.

- **Darktable instead of Lightroom:** LinuxServer.io publishes a darktable image (`lscr.io/linuxserver/darktable`) that shows the whole desktop application in a browser: one user's remote desktop, not an editor the application could embed per user. Edits made there are darktable's own XMP (`DSC_0001.ARW.xmp`), which `darktable-cli` renders exactly, so previews could match the editor, at the cost of a darktable sidecar container and full renders on the NAS. It would replace Lightroom in the workflow; darktable reads only a part of Lightroom's settings, once, on import.

How a sidecar reaches the application and stays current:

- **Sources.** A folder scan leaves `.aae` and Takeout JSON out as sidecars and would count an `.xmp` as unsupported. WebDAV refuses it with 415, and the browser's folder upload filters it out by extension. All three would accept `.xmp`, matched to a RAW of the same owner by folder and base name, case-insensitive. When a RAW and a JPEG share the base name, the sidecar belongs to the RAW.
- **Storage.** The library keeps originals by hash, and a sidecar changes on every edit, so it is not a photo: a table keeps the XMP text, its hash and the photo, one current sidecar per RAW. A sidecar that comes before its RAW waits, by path, for the RAW to arrive.
- **Updates.** A folder scan reads a sidecar again when its size or modification time changes, even if the RAW is already imported, and a WebDAV PUT over it replaces it. A changed sidecar queues `render-previews` for its photo. A removed sidecar is not seen by a scan, so the last one stays.
- **Pairs.** A RAW with edits and the camera's JPEG: today the JPEG is shown and the RAW hidden under it. With a sidecar, the edited RAW is the photo worth showing, so the pair may need to show the RAW and hide the JPEG, or show the JPEG with the RAW's metadata.
- **Cost.** Edits apply to the sensor data, so a photo with a sidecar needs a full decode at every render, about 1.4 GB for 61 MP and 2.4 GB for 102 MP, one at a time; on the NAS's N150 likely several seconds each, to be measured. Crop and orientation alone could apply to the embedded JPEG, which costs almost nothing. A Lightroom library of thousands of edited RAW would take hours to process, and every change of a setting such as the viewer size would render them again.

Draft plan:

1. A trial: a few RAW files with sidecars from a real Lightroom catalog (light and heavy edits, a crop with an angle, a portrait, a rejected and a five-star one), and Lightroom's own export of each for comparison. Parse the XMP with exiftool, which the image has (`-xmp:all`, `-XMP-crs:all`). Measure a full decode with the approximate settings on the N150.
2. Storage and matching: the sidecar table, acceptance of `.xmp` in folder scans, WebDAV and the browser, waiting sidecars, rescans on change.
3. Metadata: rating, label, keywords, title and description into the application's fields, as chosen below.
4. Previews: crop and orientation, then the approximate tone and color if chosen, in `media` behind the RAW branch, with the sidecar's hash part of what decides that previews are current.
5. Pairs, the viewer (an "edited in Lightroom" mark, download of the RAW with its sidecar), tests with small fixtures, the architecture rows, the README, the deployment guide and the changelog.

Decided on 2026-11-21: the workflow stays on Lightroom Classic. The files reach the NAS as a share Lightroom works in: originals with their sidecars in one folder, exports in another, both under the import folder. The catalog itself stays on the Mac, as Lightroom Classic does not open a catalog on a network drive. Today a folder scan copies the originals into the library, doubling the space RAW files take, and runs only when an administrator starts it; the files are to stay where they are.

Open questions:

1. Decided on 2026-11-21: the share is indexed in place, without copying; see improvement 19, which this one builds on.
2. How far to go: the Publish Service as the shown photo, with the sidecar for metadata (exact look, a click in Lightroom after edits); metadata, crop and orientation only (exact, cheap); or those plus the approximate global settings, with libvips or the DNG SDK (closer, still visibly different from Lightroom, a full decode for every edited RAW).
3. What the application does with each metadata field: the rating (the application has favorites, not stars; five stars as a favorite, or a new rating field), rejected photos (hidden, into the archive, or nothing), keywords as tags, title and description into the description.
4. Which photo a RAW + JPEG pair shows once the RAW has edits.

Pairing keeps the file name (decided on 2026-11-21): a pair needs the same base name, capture time with sub-seconds, make and model, so a repeated name alone never pairs. Exports must keep the original's file name; matching by Lightroom document IDs or the body serial number was considered and left out.

## 19. Library folders indexed in place

**Status:** merged and released in 0.5.0. Checked live on 2026-11-25 with a real share on a test instance: a first scan of 17 CR2 files, a RAW + JPEG pair, an edit, a rename, a missing file and its return, a duplicate, and the folder moved away. Left of the NAS check (step 6): scan and rescan times for a large Lightroom folder, a re-publish and a move from Lightroom itself, and the transcoder. Done in steps 1 to 5 and 7 of the draft plan: migration 00042, `Layout.OriginalOf` and the nine readers of an original; the scan itself in `backend/internal/library` (`Service.Scan`, `ingest.ImportInPlace`); changed files (`ingest.ReplaceInPlace`) with jobs that wait for an unreadable original; and the schedule, the API (`/library-folders`), the administration page and the viewer's notice.

RAW files that Lightroom works on are kept in a share on the NAS, and the application is to show them without copying them into its library (decided on 2026-11-21, see improvement 18). Today every source goes through `Ingest`, which moves the file to `originals/<owner>/<hash>` (`storage.Layout.Original`), and a folder scan copies, hashes every file on every run and is started by hand. This improvement adds a second kind of folder: a library folder, read where it is, rescanned on a schedule, with the files allowed to change, move and disappear. It is the base for improvement 18: the sidecars, the pairs with Lightroom's exports and their re-publishing all happen in such a folder.

What assumes today that the original is in the library:

- Eight places build the path from the hash: `ingest.store` (moves the file in) and `ingest.Purge` (removes it), `api/photos.go` (download and the original in the viewer), `webdav.go` (GET), `jobs.go` (processing, the motion and video HDR backfills), `transcode.go` (the source of a copy). The ML service reads the viewer preview, not the original, and is not affected.
- A photo's hash is its identity: `UNIQUE (owner_id, sha256)`, duplicates, the record a permanent delete leaves behind, the lock in `LockPhotoFile`. An original never changes.
- The transcoder reads originals at the same paths as the application, from the library mounted read-only.

Design:

1. **Configuration.** A mount for library folders, `/data/folders`, read-only, separate from `/data/import`. An administrator adds a library folder in the interface: a subfolder of the mount and its owner, one owner per folder. Photos from it are the owner's like any other; others see them through albums and shares.
2. **Where an original lives.** A table `photo_files` keeps, for each photo from a library folder, the folder, the relative path, size and modification time. A photo without a row has its original in the library as today. One function, used by the places above, gives a photo's original path. Decided on 2026-11-25: the scan also copies the path into `photos.source_path` (relative to the mount, NULL for a photo stored in the library), so that every reader needs only the photo it already has: `storage.Layout.OriginalOf(owner, sha256, mime, sourcePath)`, with `Layout.Folders` from `FOLDERS_DIR` (default `/data/folders`). `photo_files` stays the scan's own record, and the scan keeps the two in step in one transaction. `ingest.Purge` leaves a file with a source path alone. A file whose path is also in the library (the same hash uploaded earlier) keeps the library copy as its source.
3. **Scanning.** A scan lists the folder and compares each file with its row by size and modification time. Only new and changed files are hashed, so a rescan of a large folder reads directories, not files. A file whose size or time is still changing waits, as today. A scheduled job rescans each library folder at an interval set per folder, every 10 minutes by default, and the folder page has a button to scan now. A scan that is still running when the next is due is not started twice. A watcher for changes (inotify) is not part of this improvement. Hidden files, `@eaDir` and `#recycle` are left out as today; `.xmp` files are recorded for improvement 18 and not ingested as photos.
4. **Identity is the path.** A `photo_files` row is keyed by folder and path, and outlives a missing file and a permanent delete. A file at a path the folder already knows is always that row's file, unchanged or changed, whatever its hash; a hash is matched only for a path the folder has never seen. Lightroom with "Automatically write changes into XMP" rewrites JPEG, DNG and TIFF originals on every rating or keyword, and the Publish Service may delete a file before writing it again, so matching by hash would turn edits into new photos.
5. **New path.** Hashed in place, then `Ingest` without copying, with the same processing job. If the owner has no photo with that hash, it becomes a new photo with this file as its source. If the hash belongs to a photo that went missing in this folder, it is that file moved or renamed: the row takes the new path and nothing is processed again. Otherwise the file is a duplicate: its row is kept, marked as such, and never becomes a source; a photo in the trash or purged stays there, as with any scan. One photo has one source file, and a photo whose original is in the application's library is never re-pointed to a folder.
6. **Changed file at a known path.** The photo keeps its id, albums, tags, favorites, shares and its RAW pair, and takes the new hash; its previews, motion, copy, EXIF and embedding are made again. The change takes the file lock (`LockPhotoFile`) on the old and the new hash in a fixed order, as a purge or an upload may race it. If the new hash belongs to another photo of the owner, the two are not merged: the file is reported and left. A purged photo's row stays purged whatever its content, so an edit in Lightroom does not bring it back. Every rating or keyword set in Lightroom on a JPEG or DNG original changes the file, so it costs a full processing, for a DNG a full decode; RAW files with sidecars do not change.
7. **Missing file.** A file not found by two scans in a row (so a Publish Service that deletes before it writes again is not caught in between) is marked missing and its photo goes to the trash, with the reason kept. In the trash the photo shows a "file not available" notice, and download and the original zoom say the same; the previews stay. When the path comes back, with the same or another hash, the row is found again by its path, and a photo the scan moved to the trash comes out of it; one the owner moved there stays. The trash has no expiry, so nothing is purged while a file is away. A scan that finds the folder itself missing or empty stops without marking anything, as an unmounted share would otherwise send every photo to the trash.
8. **The application's own deletes.** The folder is mounted read-only, so the trash and a permanent delete never touch the file. A permanent delete removes previews and keeps the record with the hash and the path row, so the next scan skips the file; the folder page lists such skipped files.
9. **Unavailable originals in jobs.** Processing, `render-previews` (all photos, after a change of the preview settings), the motion and video HDR backfills and transcoding read the original. When it is missing or the share is down, they skip the photo and leave it for the next run instead of marking it failed, so a settings change during an outage does not fail a whole folder.
10. **Other services.** The transcoder mounts `/data/folders` read-only at the same path. The nightly backup covers the database only, as today; the originals in library folders are backed up with the share, which the deployment guide says.
11. **Interface.** An administration page for library folders: path, owner, last scan, counts of photos, missing, skipped and failed files, the scan button. The viewer's details name the file's path in the folder, and a missing file shows a notice instead of the download.

Done in step 3, as built: a changed file is read again only when its size or modification time differ and its modification time is older than the stable interval. The same hash only updates the row; a hash that is another photo of the owner is reported as a conflict and the row is brought up to date so that it is reported once; a purged photo stays purged. A photo that takes a new hash stays `ready` and keeps its previews until processing replaces them, then its preview version goes up, as the previews are written at the same paths. A processing job that finds the original unreadable snoozes for 15 minutes, or ends if the photo is in the trash; the scan queues it again when the file comes back. The other jobs skip such a photo, and the original, motion and video routes answer 404.

Done in step 4, as built (2026-11-25): migration 00043 keeps how the last scan ended (`last_result`, `last_error`) on the folder, for the page. A periodic job (`library_due`, every minute) queues `library_scan` for each folder whose interval has passed, on the queue `library` with one worker; both jobs list their unique states explicitly, as River's default includes completed jobs, which would drop every periodic run after the first for about a day (a test covers it). The API is `GET/POST /library-folders`, `PATCH/DELETE /library-folders/{id}`, `POST /library-folders/{id}/scan` and `GET /library-folders/available`, for administrators; a folder with photos is not removed, and folders may not overlap. The page is `/library-folders`, in the account menu. The viewer shows a file's path to its owner and a notice and a disabled download when the file is not available.

Found by the advisor's review on 2026-11-25 and fixed in the same step: a photo whose file went away was moved to the trash even when an identical copy was still in a library folder. Now the scan promotes the copy to the photo's source, in the same folder or in another of the owner's, in one transaction, and trashes only a photo with no copy left. The preview version of a reprocessed photo goes up in the same update that makes it ready, not after it.

Found by the advisor's second review on 2026-11-25 and fixed: whoever can write to the share could swap an indexed file for a symbolic link to a file of the application or of another user, and every reader of an original, which opens a plain path, would follow it. The scan skips links, but that did not reach the readers. Now `Layout.CheckSource` refuses a path with a link at any step below the folders mount (the mount itself is resolved once) or one that is not a regular file; `Layout.OpenSource` checks and opens without following a link at the last step. The scan, the original, video and motion routes, WebDAV and the jobs use it, and a swapped file counts as unavailable. The check and the open are two steps for the programs that take a path (exiftool, vips, LibRaw, ffmpeg): somebody who can write to the share and swaps the name between a regular file and a link in a tight loop can win the race and get another user's file into their own previews and EXIF. Decided on 2026-11-25: this is not closed in code, since it would need the file opened once and handed to every program as a descriptor, which exiftool in stay-open mode does not take. The trust model is stated instead: a library folder's share may be written only by that folder's owner and by administrators. The check stops a link left in the share by mistake or by a program, and any swap that is not a race.

Decided on 2026-11-25: uploading a photo whose file in a library folder is away, as a photo the scan moved to the trash is, makes the upload the photo's original in the library. The photo is restored as an upload restores any photo, its `source_path` and the file's row end, and the file, if it comes back to the folder, is a duplicate of it.

Decided on 2026-11-25, after the review above, and built: what a scan leaves out is kept in `photo_files` (migration 00044), so that a rescan reads directories and not files, and the page lists it (`GET /library-folders/{id}/files`, three tabs). A file that is not a photo or video is a row with the state `unsupported` and a `support_version`; it is opened again only when its size or time change or when `ingest.SupportVersion`, raised in the commit that adds a format, is above the row's, so a new format brings its files in at the next scan with no migration. A new file that could not be read is a `failed` row with the reason and is tried again by every scan. A source file that holds the content of another photo, or could not be read after a change, keeps a `problem` and `detail` until it is fixed. A purged photo's duplicate rows are listed with their photo. `.xmp` files stay skipped without a row until improvement 18 decides how it stores them.

Decided on 2026-11-25: the transcoder reports `folders: true` in its answer to `/hardware`, and the application leaves a video of a library folder without a copy, neither made nor failed, until it does. An older transcoder, which is rebuilt by hand and so may lag behind the application, would refuse the path and the copy would be marked failed for good. When the transcoder starts saying it, the copies that waited are queued, as when it first answers. The order of updating does not matter.

Done in step 5 (2026-11-25): the mount `${FOLDERS_DIR:-./data/folders}:/data/folders:ro` in `deploy/compose.yaml` and `deploy/compose.image.yaml`, in the TrueNAS YAML and in both transcoder snippets of `docs/deployment.md`, the variable in `.env.example` and the development environment of the Makefile, and a "Library folders" section of the deployment guide with the SMB ACL for `apps` and the backup note. Checked with `docker compose config -q` on both compose files and on the TrueNAS YAML with and without the transcoder, extracted from the guide. The transcoder service refused every input outside the library and the cache, so the copy of a video read in place would have failed with a bad request and been marked failed for good; it now reads the folders mount too, through the same link check as the application (`FOLDERS_DIR`, default `/data/folders`).

Checked live on the development stack on 2026-11-25 with a folder of copies of the fixtures (a Playwright script under a check administrator): the entry in the account menu, adding a folder and its first scan (three photos, one duplicate, one file that is not a photo), the dialog of files in its three tabs, a file deleted from the folder and two scans (the photo in the trash), the viewer's notice with its path and the disabled download, and the refusal to remove a folder with photos. The browser test `make e2e` was not run for this. Not yet checked live: a file that comes back, an edit in place, a move, and the transcoder.

Found by the advisor's third review on 2026-11-25 and fixed: an upload that took over the file of a photo was rolled back unless the photo was in the trash, which left an orphaned file in the library and a photo that stayed unavailable, as when the owner had restored the photo from the trash before uploading; and a transcoder rebuilt but started without the folders mount still said it read them, so its copies failed for good. The transcoder now says `folders: true` only when the mount is a directory, and answers "unavailable" and not "bad request" for a library file it cannot open, so no copy fails for a setup fault.

Draft plan:

1. Migration: `library_folders` (path, owner, scan interval, last scan) and `photo_files` (photo, folder, path, size, mtime, first scan that missed it, missing since, whether the scan put the photo in the trash). The original path function and its use in the eight places, with tests that a photo from a folder is read from there and never removed.
2. Scanning a library folder: listing, comparison with `photo_files`, hashing of new and changed files only, moves, missing files and the guard against an empty folder. Ingest without copying.
3. A changed file: the photo takes the new hash under both file locks and everything derived is made again, with the current processing and render jobs; the jobs that read originals skip an unavailable one rather than fail.
4. The scheduled job and the scan button; the administration page; the viewer's notice for missing files.
5. Deployment: the `/data/folders` mount in the three compose files and the TrueNAS YAML, the transcoder's mount, permissions for UID 568, a note on backups.
6. A check on the NAS with a copy of a real Lightroom folder: the first scan's time for the share's size, a rescan's time, a re-publish replacing a JPEG in a pair, a move in Lightroom, an unmounted share.
7. Tests, the architecture rows ("Folder scan", "Permanently deleted photos", a new "Library folders"), the README, the deployment guide and the changelog.

Decided on 2026-11-21:

1. A missing file sends its photo to the trash, where it shows with a notice; it comes back out when the file does, unless the owner put it there.
2. The scan interval is set per folder, every 10 minutes by default.
3. Subfolders do not become albums.

## 20. Safer RAW decoding

**Status:** done on 2026-11-21, released in 0.1.1. All 20 difficult files were imported on the NAS on 2026-11-21, each with a preview. On 2026-11-22 the Canon R5 II CR3 preview was checked by eye: its colours are right, and its size is 8222x5488. That is LibRaw's visible area, without the masked border of 8480x5650 and 30x24 pixels larger than the camera's own 8192x5464 crop, as LibRaw's inset crops are not applied.

From the trial of 20 hard files in improvement 17 ("Found on 2026-11-21"). Samples are the files named there, from raw.pixls.us; the check is a render of each at the default viewer size in a container limited to 4 GB, watching the peak memory.

1. **A ceiling on full decodes.** Above a pixel count, such as 120 MP, a full decode is not run: the largest embedded preview is used however small, or, if LibRaw's half-size mode can be reached through ImageMagick's `dng` coder (to check: its `-define` options), the file is decoded at half size, a quarter of the memory and still above the viewer size. A 177 MP Panasonic S1R II shot peaks at 3.9 GB today, at the container's 4 GB limit, and would stop the application on the NAS, then again after every restart, as the job runs again. The ceiling may be a setting next to the preview settings. Test: the S1R II file stays well under the limit and gets a preview.
2. **Embedded JPEGs that libvips warns about.** Load them without failing on warnings (libvips `fail` off, the default of `vips_jpegload`'s `fail_on` being checked in govips), so a Samsung S23 Ultra DNG takes its full-size embedded JPEG instead of a 1.5 GB decode. A JPEG that does not decode at all still falls through to LibRaw.
3. **No wrong image from a camera LibRaw does not know.** LibRaw 0.21.4 decodes a Canon R5 II CR3 with the colours and the masked border of an unknown camera, without an error. When LibRaw reports the camera as unknown, or ImageMagick's coder gives no colour matrix for it (to check which signal is reachable), use any embedded preview, and if there is none, mark the photo failed with a message that names the camera, rather than show a wrong picture. Canon's HDR PQ previews, in Canon's own container (`CISZ`), are not readable; this case then fails clearly.
4. **LibRaw 0.22 in the image.** Checked in the Debian archive on 2026-11-21: trixie has LibRaw 0.21.4 (`libraw23t64`), ImageMagick 7.1.1.43 and libvips 8.16.1; testing (forky) has LibRaw 0.22.3 (`libraw25`, a new soname), ImageMagick 7.1.2.35 and libvips 8.18.7, whose Debian build links ImageMagick, not LibRaw; trixie-backports has no LibRaw. Installing `libraw25` alone changes nothing, as trixie's ImageMagick links `libraw23t64`. The ways:
   - the image on `debian:forky-slim`: consistent, but testing moves under the build and has no security support to speak of;
   - testing's ImageMagick pinned into trixie: pulls much of testing with it, fragile;
   - **a backport of our own** (chosen on 2026-11-21): a build stage on trixie rebuilds Debian's `libraw` 0.22.3 source package, the runtime installs that `.deb`, and the application calls LibRaw through cgo instead of `magickload`. ImageMagick and libvips stay Debian's with their security updates; only LibRaw is ours to follow, until forky is stable. Calling LibRaw directly also gives fix 1 its half-size mode (`half_size`) and fix 3 its signal for a camera without colour data, neither of which ImageMagick's coder exposes. It replaces the decode path of improvement 17.
   Test: the R5 II file decodes with the right colours and size.

Order: 2 first, as a small change of its own. Then 1, 3 and 4 together: the LibRaw 0.22.3 backport stage in `deploy/Dockerfile`, a cgo binding to LibRaw in `media` in place of `magickload` for full decodes, with `half_size` above the pixel ceiling and a refusal for a camera without colour data. The embedded-preview path, the one-decode-at-a-time slot and the 4 GB limit stay. Tests run against the image's LibRaw with the fixtures of improvement 17; the 20 hard files are checked again as in "Found on 2026-11-21". When forky becomes Debian stable, the backport stage goes.


Implementation uses direct LibRaw 0.22.3 calls with the backported Debian package. Mosaic sensors over 120 MP use half size up to a 240 MP sensor ceiling. The unpacker also has a 1536 MiB allocation limit, and a large input that LibRaw cannot reduce to half size falls back to the embedded JPEG. Multi-colour sensors with no colour conversion are refused. The original, upright dimensions are kept for a successful half-size decode.

Local checks on 2026-11-21 used LibRaw 0.22.3 and host libvips, measuring peak process RSS outside Docker:

- Samsung Galaxy S23 Ultra 50 MP used the 8160×6120 embedded JPEG despite libjpeg warnings, at about 130 MiB.
- Panasonic DC-S1RM2 177 MP used its 1920×1280 embedded JPEG after LibRaw returned an I/O error during unpack, at about 65 MiB.
- A synthetic 123 MP Bayer DNG exercised the half-size sensor path and kept its 9600×12800 upright source dimensions, at about 593 MiB.

On 2026-11-21 the problematic RAW samples were uploaded to the NAS (Intel N150). All uploads succeeded, with no memory issues seen. No peak memory or timing figures were reported for this run.

A timed NAS run on 2026-11-21 imported all 20 difficult RAW samples in 102.1 s on the Intel N150 at 800 MHz with Turbo disabled. Magellanica Photos and PostgreSQL together peaked at 1,392 MiB of cgroup working set sampled every 250 ms. The test used three workers and the default 2048 px WebP viewer preview. The 177 MP Panasonic used its 1920×1280 embedded preview. See the [NAS comparison](benchmark.md#comparison-with-immich-and-photoprism) for the full results.

## 21. Map

**Status:** done on 2026-11-22, released in 0.2.0. The Map page, the clusters API, the `bbox` filter and the viewer's link work, with a backend test (`map_test.go`) and a step in the browser test. Not yet checked on a phone or with a large library.

A page with the user's photos on a map, by the GPS location of each, as Immich, Nextcloud Memories and Google Photos have. The viewer today links a photo's coordinates to openstreetmap.org in a new tab (`PhotoViewer.vue`); nothing shows many photos at once. Place names ([improvement 8](#8-place-names-in-the-viewer)) are a separate piece and do not block this one.

What the code gives: a location is read out of the EXIF JSON when a photo is sent (`metadata.Details`), or comes from an import (`imported_latitude`, `imported_longitude`, which apply only when the EXIF has none). The API returns it only when an administrator allows locations. There is no column to query by, so the first step is a place for the numbers.

Decided on 2026-11-22 (the options considered follow):

- **Where the map tiles come from.** This is the privacy decision: whoever serves the tiles learns what area the user looks at, though never which photos are there. The [place names](architecture.md#decisions) set the bar as "coordinates never leave the NAS, and no internet is needed".
  - OpenStreetMap's public tile servers from the browser: no setup, but the user's IP and viewed areas go to a third party, and its tile policy discourages heavy use.
  - The NAS fetches and caches tiles for the browser: IPs stay home, but the NAS still asks OpenStreetMap for every area viewed, and its policy expects a User-Agent that identifies the application with a contact, which this project has no place to put.
  - Vector tiles from a file on the NAS (Protomaps PMTiles): no outside requests at all, provided the style, the fonts (glyphs) and the sprites are served from the NAS too, as MapLibre's defaults fetch them elsewhere. Two dependencies: `maplibre-gl` and `pmtiles`. The Protomaps world build is about 120 GB; `pmtiles extract` cuts a region by bounding box and zoom, and an extract of a city at full zoom was 88 MB, with each zoom level roughly doubling the size. The administrator downloads the extract once.
- **The library** follows from that choice: Leaflet (raster tiles, small) for the first two, MapLibre GL JS for PMTiles.
- **What a click on a cluster does:** zooms in, or opens the photos of the cluster under the map at any zoom.
- **How it is entered.** A "Map" page in the menu, and a "Show on map" link in the viewer, replacing the external link or next to it.

The choices: tiles from OpenStreetMap's public servers, straight from the browser (OpenStreetMap sees the user's own IP, the viewed areas and the address of the site as Referer; the VPS in front of the NAS is not involved); a click on a cluster zooms in, and at the closest zoom or on a single photo lists the cluster's photos under the map; the viewer's link opens the Map page centred on the photo and replaces the link to openstreetmap.org, which sent the coordinates there. The library started as Leaflet and was replaced by MapLibre GL JS the same day, as Leaflet 1.9 prints a flag before its name in the credit line and the user did not want it; MapLibre also reads vector tiles, so PMTiles from the NAS can come later without another library. The map's chunk is loaded only on its page (about 300 kB gzipped).

Decided on 2026-12-15: the transfer to OpenStreetMap is stated, not hidden. The Map page creates its tile source only after the server has answered that there are located photos, so no tile is asked for where locations are hidden or the library has none (before, the tiles of the first view were asked for at once, whatever the answer), and a line under the page's title says what OpenStreetMap sees; [deployment](deployment.md) and the README say the same. An administrator's setting for the tile source, or a tile file on the NAS, is still open.

Decided on 2026-11-22: whose photos are on the map, as on the memories page and the timeline with shared photos: the user's own and those shared with them, without the user's archive, the trash and hidden versions.

Plan, as built, with these differences: the `bbox` filter is on `/photos` and `/photos/months` only (the facet lists of `/photos/cameras` ignore it, and the box still answers 403 there where locations are hidden); the menu item is always shown, and the page says that locations are hidden when the API answers 403, as the setting is the administrator's and the API gives other users no way to read it; MapLibre's zoom counts 512 pixel tiles, so the API gets its zoom plus one; the browser test uploads the located `rotated.jpg` for the administrator and purges it at the end of its step, as the other users' photos are not on the administrator's map.

1. **Coordinates in the database.** Generated columns `latitude` and `longitude` on `photos`, as `camera` and `lens` are: `COALESCE` of the EXIF value and `imported_latitude`/`imported_longitude`, so a location an import records later is on the map with no job. The SQL expression is immutable and accepts what `location()` in `metadata.go` accepts: numbers (checked with `jsonb_typeof`), the range of 90 and 180, the sign from the reference letter, and 0,0 as no fix; the two are kept in step as `is_raw_mime` and `storage.IsRAW` are, with a test that runs both on the same tags. An index on them for bounding boxes.
2. **API.** `GET /photos/map` takes the bounding box and the zoom and returns clusters (the centroid of its photos, their number, a cover photo) computed by grouping into a grid whose cell follows the zoom, on the Mercator y rather than the latitude so that cells do not stretch near the poles. A `bbox` filter joins the timeline filters (`ListTimeline`, `CountTimelineMonths`, `ListCameras`, `ListLenses` and `timelineFilter`), so that the photos of a cluster open in `PhotoBrowser` with the viewer, selection and bulk actions. On the frontend it also goes into `listFilters`, `withoutFilters` in `stores/photos.ts` and `filtered` in `TimelineView.vue`. Both endpoints answer only when an administrator allows locations, and so does `bbox` on `/photos`, `/photos/months` and `/photos/cameras`: otherwise anyone could find the coordinates of shared photos by narrowing the box.
3. **Page.** `MapView.vue`, loaded lazily so that the map library stays out of the main bundle: the map with cluster markers showing a thumbnail and a count; a click as decided above. The viewer's "Show on map" opens the page centred on the photo. The menu item and the link are hidden when locations are off.
4. **Tiles.** As decided above, with the attribution the source asks for; the application sets no Content-Security-Policy today, so no header changes. With PMTiles, the administration page says where the file is and the route that serves it supports range requests, as originals do.
5. **Tests.** The backend: clusters at two zooms, the bounding box across the date line, an imported location, shared and archived photos, and no answer when locations are hidden. One step in the browser test after "an administrator shows where photos were taken", which already has a located photo; it checks the markers and counts and does not depend on tiles.

## 22. Demo activity log

**Status:** Implemented. Public demo rollout pending.

Decided on 2026-11-23: keep web login and upload events in PostgreSQL across demo resets. Start with operator-only SQL reports, 30 days of retention, a row cap, browser and OS, and a separate random session ID for grouping actions. Omit client IP addresses. An administrator page that shows the report and the latest events was added on 2026-11-24 (decided on that date), as the SQL report alone needed shell access to the VPS. The shared demo account makes session counts more informative than account counts.

1. **Schema and activation.** Add a Goose migration for a dedicated activity schema and use sqlc for inserts and document read-only SQL reports. Enable recording explicitly on the demo and default it off elsewhere. Use a timestamp with time zone, action, outcome, HTTP status, optional account ID and session ID, browser and OS family, and optional media type, size in bytes, media ID, and reset generation. Use historical IDs without foreign keys to library tables. Use the reset generation with media IDs because the restore can rewind sequences. Omit raw user agents, submitted login names, credentials, cookies, authentication tokens and hashes, file names, and file contents.
2. **Web login.** Generate an independent random activity session ID when a web session is created and store it with the session so authenticated uploads can use it. Leave it empty for rejected attempts or sessions created before the migration. Record successful session creation, rejected credentials or disabled accounts, invalid requests, and internal errors with separate outcomes. Preserve the existing authentication responses.
3. **Web upload.** Record one event per request that reaches the authenticated upload handler. Distinguish newly accepted files, duplicates, restored files, rejections, and server errors. Keep the ingest outcome if album insertion or response preparation fails after ingest. Use the HTTP status to expose that failure in reports. An accepted upload can still fail background processing. Proxy rejections, WebDAV, folder imports, and background processing are outside this scope.
4. **Writes and service checks.** Use a short bounded write timeout and warn in the service log if the event cannot be stored. Preserve the operation result and avoid retrying the upload or login. Give the maintenance script a deployment-only secret marker to suppress its own login events after validating the marker on the server. Keep the marker independent of authentication and out of logs. A loopback peer alone is insufficient because the tunnel connector uses loopback.
5. **Reset and retention.** Explicitly exclude the activity schema when creating the demo baseline. Verify the real `pg_restore --clean` command against both a pre-migration baseline and a regenerated baseline in a disposable database. Keep the reset generation in the activity schema and advance it before accepting traffic after a restore. Prune old rows in batches under the maintenance lock before checking disk pressure. Start with a proposed target of 100,000 retained rows alongside the 30-day cutoff, and check table and index size before deployment. Periodic pruning makes this a retention target. Verify PostgreSQL can reuse space after pruning and account for the journal in the disk budget. Check whether ordinary backup jobs include it and apply the retention policy to any retained copies.
6. **Reports.** The administrator page (`/activity`, `GET /api/v1/activity`) shows the same daily summary and the newest events, 100 at a time, with the journal's browser, system and short session ID, and says when recording is off. Provide read-only SQL examples grouped by day in Europe/Berlin for successful and rejected logins, upload outcomes, and distinct sessions with newly accepted or restored uploads. Count uploads from older sessions with no activity ID in upload totals. Treat the session count as an activity measure for a shared account.
7. **Verification and rollout.** Cover recording disabled, login outcomes, maintenance logins, session correlation, new files, duplicates, restores, media rejection, album failures, and write failures in backend tests. Verify age and row pruning, the reset generation, and continued recording after both reset triggers using a disposable demo database. Deploy the migration with recording disabled, verify the baseline and maintenance configuration, then enable recording and check a smoke-test login and upload in the SQL report.

## 23. Sign in with OIDC

**Status:** built on 2026-11-24: configuration, the flow, linking, account creation, the settings and the identities API, with tests on a fake provider, and the interface: provider buttons on the sign-in page, linked providers in the profile, the sign-in settings on the administration page, in all ten languages. The browser test does not cover it, as it would need a provider. A first password for an account made by a provider is built on 2026-11-25 (see below). Checked by hand with Google on 2026-11-25 (see below). Not done: Apple and Yandex ID.

Single sign-on through OpenID Connect providers: Google, and self-hosted ones (Authelia, Authentik, Keycloak), as Immich and PhotoPrism have; then Apple and Yandex ID as later steps. Today only a login and an argon2id password exist (`internal/auth`, `internal/api/session.go`), with sessions in HttpOnly `SameSite=Lax` cookies.

Decided on 2026-11-24:
- The full authorization code flow with PKCE, with `github.com/coreos/go-oidc/v3` and `golang.org/x/oauth2`.
- Several providers at once, each with its own client. There is no shared client for the project, as the redirect address belongs to each installation: the administrator registers the application with each provider.
- The order: generic OIDC (which covers Google) first, then Apple, then Yandex ID.
- Creating a user on first sign-in is an administrator setting, off by default. When it is on, anyone the provider lets in is created, with the role user; the public demo uses this. An optional list of emails and domains narrows it to those, and the administration page says plainly that with no list the setting is open registration.
- The password form stays visible to everyone. With password sign-in turned off for ordinary users, the form accepts only administrators, which is the way in when a provider is unavailable.
- A proxy header (`Remote-User`) is left for later.

Checked against the code on 2026-11-24:
- The session cookie is `SameSite=Lax` (`session.go`), so the redirect back from a provider carries it. Apple answers with a cross-site POST (`form_post`), so the state cookie for Apple must be `SameSite=None; Secure`.
- Creating a WebDAV app password asks for no account password, so users without a password can make them. Changing the password asks for the current one: a user without a password needs a "set a password" path with no current password, and signing in again at the provider as the proof.
- The sign-in handler creates the session inline, with the activity event of [improvement 22](#22-demo-activity-log). It becomes one function that password, OIDC and TOTP sign-ins all call, so each one starts a session with an activity session ID and records its own outcome (callback rejected, user disabled, code wrong).
- The configuration (`internal/config`) has no public base URL and no signing secret.

Built on 2026-11-24, with these differences from the plan below:
- The routes are under `/api/v1/auth/oidc/{id}/login` and `/callback`, as the rest of the API is, and the provider's id is its number in `OIDC_<n>_*`. `GET /api/v1/auth/options` lists the buttons for the sign-in page, `GET`/`PUT /api/v1/settings/sign-in` hold the settings, and `GET /api/v1/me/identities` and `DELETE /api/v1/me/identities/{id}` the linked providers.
- A first sign-in never takes over an existing account by its email, even a verified one. An existing user links a provider from the profile, signed in with the password (`login?link=1`, which carries the user in the signed cookie and checks it again on return), as the take-over by a claimed address was the risk the review raised. A link that fails ends on the profile page with the reason, a sign-in on the sign-in page. A first sign-in with an unknown identity creates an account when the settings allow, and otherwise ends with `no_account`. `users.email` is kept for display and filled for created accounts.
- The state cookie is `SameSite=Lax`, which the redirect back from Google needs; Apple's `form_post` will need `None`.
- All sign-ins start their session in `startSession` and record a `login` event in the journal of improvement 22 with the outcome (a rejected return records `rejected`, a failure `error`); a link to an account records none.
- A user created by a provider has an empty password hash, which no password matches. Such a user cannot yet set a password: changing it asks for the current one. The profile hides the password button for such an account (`hasPassword` on the user).
- A provider with a private certificate authority is not accepted yet.

A first password for an account made by a provider, built on 2026-11-25 (the plan above left it open):
- The profile links to `GET /api/v1/auth/oidc/{id}/login?password=1`. It needs a session and an account with no password (409 otherwise), sends the provider `prompt=login` and `max_age=0`, and keeps `SetPassword` in the signed state cookie.
- On return, the identity must be one linked to the signed-in account (`wrong_account` otherwise), and `auth_time`, when the provider sends it, must be under five minutes old (`expired`). Google honours `prompt=login`: it asked for the account again on 2026-11-25. A provider that ignores it counts the existing session, which proves the same person holds both sessions, not that the password was typed again.
- The return sets a cookie signed with `SESSION_SECRET` under its own purpose, valid five minutes, for the path `/api/v1/me/password` only. `POST /me/password` takes it in place of the current password, and only when the account has no password. The cookie is cleared after a password is set.

Checked with Google on 2026-11-25, on the development stack opened at `https://localhost` with `PUBLIC_URL=https://localhost` and the redirect address `https://localhost/api/v1/auth/oidc/1/callback`: the sign-in page, the full flow with an unknown account (`no_account`), linking from the profile and signing in through it, unlinking, creating an account on a first sign-in (login from the email, role user, no password), refusing to unlink the only way in, a first password after Google asked for the account again, and the list of addresses (a foreign address refuses, a matching one creates). The page must be opened at the same host as `PUBLIC_URL`, as the state cookie is kept per host. It found two interface bugs, fixed: the hint under the list of addresses held an unescaped `@`, which vue-i18n reads as a link, so the administration page failed to render when the setting was on; and the refusal to unlink was shown in the alert at the top of the profile, out of sight. Not checked: Google's own consent screen for a second Google account, a provider with a private certificate.

The plan:

1. **Configuration.** One block of environment variables per provider (`OIDC_1_ISSUER`, `OIDC_1_CLIENT_ID`, `OIDC_1_CLIENT_SECRET`, `OIDC_1_NAME`, and so on), because the secret belongs in the environment and a wrong value must not be changeable from the page it would lock. A public base URL (`PUBLIC_URL`), required once any provider is set, and a secret (`SESSION_SECRET`) that signs the state cookie. When either is missing the application refuses to start with OIDC configured and says which. The administration page shows each provider as on or off, the redirect address to register, and the settings of the plan above. The compose files, the README quick start and `docs/deployment.md` get the new variables.
2. **Flow.** `GET /auth/oidc/{provider}/login` stores state, nonce and the PKCE verifier in a signed cookie that lives ten minutes and redirects; `/callback` checks them, exchanges the code, verifies the ID token (signature, issuer, audience, nonce, expiry) and starts the session through the shared function. The redirect address is built from `PUBLIC_URL`, never from request headers, as the application sits behind Caddy and may sit behind a VPS.
3. **Linking.** A table `user_identities` (user, issuer, subject, email at the last sign-in, created), unique on issuer and subject, so one user can have several providers. The key is never the email. A first sign-in finds the user by identity; otherwise by a verified email that matches an existing user, then asks to confirm with the account password when the user has one, as a provider that lets anyone claim an address could take over an account. Otherwise it creates a user if the setting allows and the list admits the address. An address with `email_verified` false is never matched or admitted.
4. **Login for a created user.** From `preferred_username`, else the part of the email before `@`, else `name`; reduced to what `ValidateLogin` allows and given a numeric suffix until unique. Apple may give only a relay address and no name, so the fallback ends in `user-` and a short random string.
5. **Disabled users and sessions.** A disabled user is refused with the same message as for a password. Signing out ends only the application's session. A user with no password and one identity cannot unlink it.
6. **Interface.** A button per provider on the sign-in page, a list of linked identities in the profile, strings in all ten language files.
7. **Deployment note.** Google accepts only HTTPS redirect addresses on a public domain, so an installation reached by an IP or `truenas.local` cannot use it; Authelia, Authentik and Keycloak have no such limit. `docs/deployment.md` says so.
   Checking by hand (written on 2026-11-24; the provider-side limits come from memory and are not verified):
   - The application's own certificate may be self-signed: the browser, not the provider, returns to `/api/v1/auth/oidc/{id}/callback`, so accepting the warning once is enough, and the application's requests to Google use Google's certificate. The development stack at `https://127.0.0.1` can be used.
   - `PUBLIC_URL` must give exactly the redirect address registered with the provider, port included.
   - Google is said to accept `http://localhost` and `http://127.0.0.1` for development, so `PUBLIC_URL=http://localhost:8080` with `COOKIE_INSECURE=true` also works. A LAN address or `truenas.local` is refused.
   - Apple accepts neither localhost nor an IP address: checking it needs a real domain with HTTPS, through a tunnel or the VPS.
   - A self-hosted provider with a self-signed certificate does not work yet: discovery uses Go's default HTTP client, which rejects it. Either its CA goes into the system store of the container, or the code takes a CA file (`oidc.ClientContext`); left for when someone needs it.
   - The backend tests use a fake provider on `httptest` and need no network.
8. **Tests.** A fake provider in the backend tests (discovery, keys, token endpoint): a first sign-in with and without creation, with and without a list, an existing user matched by identity and by a verified email, a wrong state, nonce, audience and expiry, an unverified email, a disabled user, the password form closed to ordinary users, and the activity events. No browser test: it would need a provider container.
9. **Apple (later step).** The user has a paid developer account (2026-11-24). The client secret is a JWT signed with the application's own ES256 key and renewed at least every six months, the answer comes as `form_post`, the name arrives only on the first sign-in, and the address may be a relay. Written when the first step is done.
10. **Yandex ID (later step).** Not described until its documentation has been read: whether it publishes a discovery document and an ID token is not checked.

## 24. Two-factor sign-in (TOTP)

**Status:** built on 2026-11-25, with tests (`internal/api/twofactor_test.go`, `internal/auth/totp_test.go`) and the interface: a step on the sign-in page, a section in the profile, a reset on the users page, in all ten languages. Checked by hand with a real authenticator app on 2026-11-25, on the development stack: turning it on with the QR code and a code, the code step after the password, a wrong code, a code of the same time step refused, a recovery code accepted once and refused the second time, and turning it off with the password and a code (the secret is cleared). The administrator's reset was not checked by hand (a Go test covers it). The browser test does not cover it.

Differences from the plan below:
- The password step answers `202` with `{twoFactor, token}` instead of a session; `POST /api/v1/login/totp` takes the token and a code. The token is signed (HMAC) under a key derived from `TOTP_KEY`, not `SESSION_SECRET`, which exists only with OIDC; it holds the user and the expiry, so nothing is stored.
- The code step has its own limiter key per user id (`totp:<id>`), shared by turning it on and off. Turning it off asks for the password and a code, and a wrong password counts too.
- A user with no password cannot turn it on: it protects the password. The profile hides the section for such an account.
- The start-up check (`DisableUnreadableTwoFactor`) turns it off for everyone whose secret the key cannot open, and a missing key counts as that. It writes a warning with the logins; the administration page does not show it.
- A recovery code is ten characters in two halves (`xxxxx-xxxxx`) from a 31-letter alphabet without look-alike characters; capitals, spaces and the dash do not matter.
- A code of the time step used to turn it on is spent, so a sign-in in the same 30 seconds waits for the next one.

The plan, as it was reviewed on 2026-11-24:

A second step after the password: a time-based code from an authenticator app, with one-time recovery codes. Decided on 2026-11-24: TOTP and recovery codes only, no WebAuthn; `github.com/pquerna/otp` for the codes and the QR picture, made on the server. It does not apply to an OIDC sign-in, where the provider answers for the second factor, nor to WebDAV app passwords, which are random and revocable per device.

Checked against the code on 2026-11-24: password sign-in has no rate limit today, so limiting attempts is new work here and is not assumed; without it a six-digit code can be guessed.

1. **Limiting attempts.** Done on 2026-11-24 for the password form (`auth.Limiter`, used by `login`): after 5 wrong passwords for one login the login waits 30 seconds, then 1, 2, 4 minutes and so on up to 15, answers 429 with `Retry-After`, and is forgotten an hour after its last failure or after a correct password. The key is the login, whether or not the account exists, so the answer does not tell them apart. It is not per address, as the application behind Caddy sees only the proxy, and a VPS in front would add a second hop; the cost is that someone can keep a known login waiting, while sessions, OIDC and the administrator's other logins are not affected. Changed on 2026-12-03 for the password form: the wait counts per login and address, with a second one per login from all addresses after 50 wrong passwords, and `CLIENT_IP_HEADER` names the header in which a trusted proxy gives the address, as on the public demo anyone could keep `demo` waiting. The state is in memory. The code step of sign-in uses the same limiter under its own key.
2. **Secret storage.** The secret has to be readable by the server, so it is encrypted with AES-GCM under a key from the environment (`TOTP_KEY`); 2FA cannot be enabled while it is missing. The key is needed to restore a database on another machine, so `docs/deployment.md` says to keep it with the backups, and a restore without it turns 2FA off for those users and tells the administrator.
3. **Enrolment.** The profile shows the QR code and the secret, and turns 2FA on only after a correct code. Ten recovery codes are shown once and stored as SHA-256 hashes, as app passwords are.
4. **Sign-in.** A correct password returns a pending token valid for five minutes instead of a session; `POST /auth/totp` with that token and a code starts the session through the shared function of improvement 23. A code is accepted once per time step, with one step of clock drift.
5. **Turning off and loss.** Turning it off asks for the password and a code. An administrator can reset a user's 2FA on the users page, which is the recovery when the codes are lost. Changing the password keeps 2FA.
6. **Interface and tests.** A step on the sign-in page, a section in the profile, strings in all ten languages. Backend tests for the pending token's expiry, a reused code, a recovery code used twice, the rate limit, the administrator's reset, and a sign-in by OIDC that skips the step.

## 25. Near-duplicates and bursts

**Status:** step 1 built on 2026-11-25, with tests (`internal/similar`, `internal/api/similar_test.go`, `internal/media/hash_test.go`): the hash of each preview, the job that finds the pairs, the groups, the two kinds of resolution and the page with a tab for each tier, in all ten languages. Checked by hand by the maintainer on 2026-12-02; the browser test does not cover it.

Built on 2026-11-25, with these differences from the plan below:
- The limits are constants in `internal/similar`, not settings; the administration page does not show them yet.
- The job works only on vectors that exist, so it finds nothing for a photo the ML service has not embedded. The check from time and camera without the ML service (default for question 5) is not built.
- The review page shows every photo of a group, and a chain of similar frames can make a large group; groups are connected components of open pairs. The answer holds at most 200 groups, the newest first.
- Stacks in the timeline, and with them the profile setting that turns grouping on, are not built: the page is the only place a group shows. Without them every photo stays its own tile.
- Resolving moves albums (and a chosen cover), tags, favorites, shares, the choice to show the photo to everyone and a description the kept photo lacks. The archive marks stay where they were. A photo of a library folder goes to the trash like any other; the file on the read-only mount stays.
- A photo is looked at again when its vector is made again (`similar_checks` holds the time of the vector it used). Its open pairs are replaced, and the pairs marked as not the same stay.

What exists today: exact duplicates (`UNIQUE (owner_id, sha256)`, so an upload of the same bytes adds nothing); "similar photos" in the viewer (`SearchSimilarPhotos`: the nearest vectors the viewer can see, no threshold, no ML service needed); `photo_links`, which hides a file under another photo (`live`, `edited`, `raw`). What is missing: telling that two different files are the same shot (a resized or re-saved copy, a copy from a messenger, an edit made elsewhere) and grouping the frames of a burst, which Immich, PhotoPrism (stacks) and Ente have in some form (see the comparison in `promotion.md`; the competitors' columns come from memory).

Facts checked against the code on 2026-11-25:
- Vectors are `halfvec` of any size per photo and model (`photo_embeddings`), searched by an exact scan; an HNSW index is added only when it gets slow (`architecture.md`). A pass over a library, one nearest-neighbour query per photo, is quadratic with an exact scan. Cost on the NAS is not measured. The column has no dimension, so an HNSW index would be a partial expression index per model (`(embedding::halfvec(N)) WHERE model = …`), and a filter by owner on top of an approximate search loses recall.
- The EXIF of every photo is kept whole in `photos.exif`, including `DateTimeOriginal`, `SubSecTimeOriginal`, `Make` and `Model`; RAW pairing already compares them (`ListRAWVersionCandidates`). No burst tag is read anywhere (`BurstUUID` of Apple's maker notes, Google's burst file names are not looked at), and the development library has none.
- `photo_links.hidden_id` is the primary key, so a file hides under one photo only. `live` and `raw` are each unique per shown photo (`photo_links_live_key`, `photo_links_one_raw`, migrations 00028 and 00035); `edited` is not. `kind` has a CHECK list, so a new kind needs a migration. The trash, restore and purge follow links with recursive queries, so every file hidden under a photo goes to the trash with it, out of it and away for good. That is right for a Live Photo video or a RAW and wrong for a burst, where a person trashes single frames.
- A scan of a library folder counts the file of a permanently deleted photo as `Purged` and does not import it again (`library/scan.go`), but the application cannot remove the file itself on the read-only mount: "remove the duplicate" there means the trash and then a purge of the record.
- SigLIP vectors are semantic: a burst frame, a re-saved copy and "the same spot, another shot" all sit close, so one cosine threshold may not separate them.

The plan, with the choices still open:

0. **Calibration.** Before any threshold: for pairs from the development library (2,111 photos, 14 users), the owner's Photos library and Takeout exports, list the distances of pairs a person calls "the same shot", "a burst frame" and "the same place, another shot", and read where they separate, for each signal under question 3. The pairs need labels by a person; contact sheets at rising distances, as `sheet.mjs` makes for the demo library, can collect them. It needs `make ml` started by the owner, and the Photos library is read through an APFS clone with consent each time. The threshold is a setting on the administration page with a default from this.
1. **Candidates.** A periodic job after embedding, for photos not checked yet, in the owner's library only, leaving out hidden photos, the trash and videos (a poster of a video is not a photo; videos are out of the first step) as `SearchSimilarPhotos` does, so a pair already linked as `edited` or `raw` is not offered again. A burst is narrower: the same `Make` and `Model` and a capture time within a few seconds, with the sub-second tags where they exist. A duplicate has no time limit. The "checked" state is kept per photo and signal, and cleared when the photo is embedded again or its file changes.
2. **Groups.** Matching is not transitive (A near B, B near C, A not near C): a group is a connected component, or each photo has an anchor, decided with question 2.
3. **Resolving.** Moves the albums, tags, favorites, shares, description and public-link entries of the removed photos to the kept one, or leaves them (question 6). A pair marked "not the same" is stored by photo ids, not by model, so a change of `ML_MODEL` or an edited library file does not bring it back.
4. **Interface and tests.** Backend tests with a fake set of vectors, as for the text search; the interface is checked by hand on the development stack.

Step 0, first results, measured on 2026-11-25 with the base model (`siglip2-base-patch16-384@1`) on the 222 photos of the `demo` library (public domain, so they could be looked at) and on one pair of the owner's own photos. The vector is the cosine distance of the viewer previews; the hash is a 64-bit dHash of the viewer preview (9×8 grey), compared by the number of differing bits. A copy was made from each of 30 photos with ffmpeg:

| Copy of the same photo | Vector distance, median (largest) | Hash bits, median (largest) |
|---|---|---|
| half size, a messenger copy (1280 px), heavy JPEG recompression | 0.000 (0.044) | 0 (1) |
| brighter, more contrast | 0.006 (0.012) | 1 (15) |
| black and white | 0.070 (0.151) | 0 (9) |
| crop to 90% | 0.011 (0.025) | 9 (21) |
| crop to 75% | 0.023 (0.101) | 19 (31) |
| **the closest other photo** of the same library | 0.197 (closest 0.014) | 18 (closest 10) |

- The hash separates resized and recompressed copies cleanly: at most 1 bit of 64 for them, and no other photo of the 222 closer than 10 bits. It does not see crops, and a colour or contrast edit can move it by up to 15.
- The vector sees every kind of copy at 0.15 or less, and most at 0.03 or less. But the closest wrong answer of the library, two shots of the same castle from two steps apart 40 minutes apart, is at 0.014, closer than a crop to 90% (0.025). So **the vector alone cannot tell a copy from "the same place, another shot"**, and a threshold alone, for either signal, is not enough.
- A pair of the owner's own photos (two frames of one scene from one phone, five seconds apart) is at 0.019 by the vector and 11 bits by the hash, so the hash does not catch it and the vector does. Its next neighbours, other shots of the same place about four minutes earlier, are at 0.042, 0.058 and 0.074. Both files carry the same `DateTimeOriginal` and the same `SubSecTimeOriginal` although their file names, which hold the time, are five seconds apart: the capture time of this phone cannot tell a burst frame from the next one, and the file name has to be read as well.
- What the first results suggested: a vector distance under a tight limit plus a second reason (a hash of at most 6 bits, or a capture time within seconds). The second part below, on real pairs, changes it: see there.

Step 0, second part, measured on 2026-11-25 on labelled pairs of the owner's own libraries (two libraries, 1,837 items, only photos with camera data). Candidates were the three nearest neighbours of each photo under a distance of 0.12, 2,374 pairs, of which 103 were sampled across six distance bands and labelled by the owner on contact sheets without seeing the numbers: 6 copies or edits of one photo (S), 35 burst frames (B), 41 the same place in another shot (P), 21 different (N). The tables here count pairs, not photos, and the proposals that matter are estimated for the whole candidate set by weighting each band by its real size:

| Class | Vector distance, median (range) | Hash bits | Capture time apart |
|---|---|---|---|
| S copy or edit | 0.007 (0.004–0.012) | 0, 1, 6, 19, 26, 31 | 0 to 3 s in 4 of 6 |
| B burst frame | 0.028 (0.009–0.073) | 3 to 33, median 23 | 1 s to 2 h, median 39 s |
| P same place, another shot | 0.029 (0.005–0.117) | 4 to 35, median 23 | 0 s to 4 days, median 3 min |
| N different | 0.072 (0.017–0.117) | 24 to 39 | 9 s to 11 days |

- A burst frame and "the same place, another shot" cannot be told apart by any signal measured here: by vector distance, hash, capture time or image size. 21 of 35 burst pairs are within a minute of each other, and so are 16 of 41 of the others; the owner's own labels put burst frames up to two hours apart and "another shot" at 0 to 5 s. The data holds one kind of relation, shots of the same scene, and the owner's split into burst and not a burst is a judgement about it, not a property of the files. The best rule tried (vector at most 0.03, time within 10 s, same size) found 14 of the 41 burst-or-copy pairs with 5 wrong, and a wider one found more with more wrong.
- The hash is of little use outside copies: of the 6 copies or edits only 3 are within 6 bits (the others are edits and crops), and it alone cannot separate any other class.
- **Near-identical frames** (`vector <= 0.012` and either `hash <= 6` or a capture time within 3 s): about 27 proposals in the two libraries, about 24 right if frames of a burst count as right, about 17 if only copies and edits do. The wrong ones are frames taken a few seconds apart, which are fit to review for the same reason.
- **Same scene** (`vector <= 0.03`): about 274 proposals, about 269 right (precision about 0.98); at 0.05 about 925 proposals, about 758 right (0.82); the time limit of 15 minutes adds almost nothing. The estimate weights the sampled bands by the number of pairs in each, and a band of 24 sampled pairs is a wide margin of error.
- Capture time cannot be taken as exact: at least one phone writes one time for frames that its file names put five seconds apart, so the sub-second tags and the file name must be read too, and a missing time must not count as a reason.

Decided on 2026-11-25:
- **Order:** the review page for near-duplicates comes first, then bursts on the same candidates job (question 1).
- **Storage of groups:** a separate stack table (stack, photo, cover), not a new kind in `photo_links`, so the trash, restore and purge stay as they are and a single frame can be trashed or a new cover chosen (question 2). The timeline does not collapse stacks in the first step; the review page is the only place a group shows.
- **Signal:** both a perceptual hash of the grid preview (dHash, computed in processing on libvips, no ML service) and the SigLIP vector, each with its own threshold found in step 0 (question 3).
- **Two tiers of groups** (question 9, decided on 2026-11-25): *duplicates* are copies, edits and near-identical frames (`vector <= 0.012` and `hash <= 6` or a capture time within 3 s), *similar shots* are shots of one scene (`vector <= 0.03`). Both come from one candidates job, and the review page has a tab for each. The limits are settings with these defaults.
- **Grouping in the timeline is a setting of each user, in the profile, off by default** (decided on 2026-11-25). Without it every frame is its own tile. It covers only the stacks of similar shots; a Live Photo, a RAW and the original of an edit stay hidden as before. The review page does not depend on it. The first step builds no stacks in the timeline, so the setting arrives with them.
- **Burst grouping only proposes:** the owner confirms; nothing is hidden or deleted without the owner (question 4).

Defaults for the rest, which hold unless the owner says otherwise:
- A burst may be proposed without the ML service, from time and camera and the hash, since it is only a proposal (question 5).
- Resolving a duplicate moves the albums, tags, favorites and shares of the removed photos to the kept one (question 6).
- Videos are out of the first step, and a recipient of a shared photo sees no stack, as stacks are not in the timeline yet (question 7).
- HNSW is added after a measurement on the NAS (question 8).

Questions that were asked (kept for the record):
1. Which first: a review page for near-duplicates, or stacked bursts in the timeline?
2. Representation of a burst: (a) a new kind in `photo_links`, or (b) a separate stack table, or a review page only.
3. Signal: SigLIP vectors, a perceptual hash, or both.
4. Automatic grouping of bursts with an unstack button, or only a proposal.
5. Whether the burst check may run without the ML service.
6. Whether albums, tags, favorites and shares move to the kept photo.
7. Whether a recipient sees the owner's stack collapsed, and whether videos are in scope.
8. An HNSW index now, or after a measurement on the NAS.
9. Added after step 0: what a "group" is. The data has no line between a burst and "the same place, another shot", so a stack can be (a) only near-identical frames and copies (about 27 proposals in the owner's two libraries, precise), or (b) every shot of one scene at `vector <= 0.03` (about 274 proposals, precise, bigger and fuzzier groups), or both as two tiers, the first called duplicates and the second similar shots.

## 26. People

**Status:** built in the ML service, background queue, database, private API and People page. The reliability follow-up below is implemented. Grouping was calibrated on 2026-11-28 on one instance and fixed the same day (below); its limit still needs an instance with more people. The HTTP route was checked with real weights on one public photo and one synthetic image without faces. The pages were redone on 2026-12-02 (end of this section) and are left to be checked by hand.

People is a private page of face groups from the owner's library. A group opens a photo grid, can be named or renamed, and can be merged with another group. The owner can move a face to a different or new group or ignore a wrong detection. A group represents a person the owner recognizes, with names entered by the owner.

1. **Inference pilot.** The [optional endpoint](development.md#face-inference) uses [YuNet](https://huggingface.co/opencv/face_detection_yunet) for detection and [SFace](https://huggingface.co/opencv/face_recognition_sface) for face vectors, with OpenCV headless on CPU. Next, use a small labelled sample with multiple people in a frame, the same person in different conditions and similar-looking people. Record false matches, missed matches, time and peak memory on the host running the ML service before setting a threshold.
2. **Background indexing.** Use the opt-in face capability of the existing self-hosted ML service, with a separately versioned face model and work queue. Reuse viewer previews, health polling and bounded retries. Index only ready, visible still images owned by the account. Record successful scans with zero detections and bind results to the source revision and model. Recheck eligibility and revision when committing a result after inference. Keep face data on the home network and disable the feature by default.
3. **Grouping and corrections.** Store relative face bounds, vectors and group assignments privately, with owner-scoped lookups and mutations. Match against representative faces and create a new group when the best match is weak or the next group is too close. Serialize indexing and manual edits for each owner. Keep manual moves, merges and ignored detections across ordinary rescans; a changed source hash clears its detections. A new model applies to new photos and uses groups with vectors from that model. Existing scans retain their assignments. Trash hides detections and restore makes them visible again. Purge removes biometric data and cover references even when the photo row is retained.
4. **Page and checks.** The page groups face occurrences by photo and shows a separate correction action for each face (replaced on 2026-12-02, below). Serve covers through an owner-checked route with private, non-cacheable responses. Shared albums, public links and administrator photo views never expose another account's people data. Test access across two accounts, a photo with no faces, simultaneous indexing and correction, reprocessing after a library-file edit, and trash, restore and purge. Add translations for all ten languages.

Decided on 2026-11-26: run face inference in the existing optional ML service on a trusted home host. The NAS does not have to run inference.

### Face scan reliability follow-up

Implemented on 2026-11-27. These changes cover queue reliability and scan diagnostics.

1. **Verify offline scheduling.** Finish checking the existing change that gates queue insertion on the last health result. Search indexing needs the configured embedding model. Face scans need a token and a supported face model, even if the search model differs. Test an empty configuration, an unreachable service, search only, and a return to service. Verify that River inserts no new ML jobs after the health check reports an outage. Previously recorded jobs age out of the hourly counter normally.
2. **Handle outages during a scan.** Distinguish transport failures and temporary service responses from photo errors using typed errors. Pause the batch when `POST /faces` times out, loses its connection, is rate limited or receives a temporary gateway or availability response. Report authorization, capability and incompatible responses as service problems. These failures and worker cancellation leave the photo's scan record alone and stop the batch before another photo is sent. Keep photo errors, such as a missing preview or a 413 or 422 response, in the photo-level journal and retry them with the existing delay. Treat HTTP 500 as a service failure even when health advertises the model. Exclude runs interrupted before processing any photo from the completed counters. Test an outage after a successful health check, recovery of the same photo, and a rejected preview when the service stays up.
3. **Make a photo's status inspectable.** Show face service availability in Logs → ML, including when search works and faces are disabled. Provide an administrator lookup by photo ID so the latest-50 view does not hide an older result. Reuse the worker's current eligibility rules and match scan records by the current source hash. Distinguish a photo waiting for a scan, a photo ineligible for scanning, a recorded error, and a completed scan with its face count, including zero.
4. **Verify the preview and backfill path.** Use a fake ML service to assert that an existing ready RAW photo sends the bytes of its stored viewer preview to `/faces`. Check that a RAW + JPEG pair scans only the visible JPEG and that subsequent runs skip photos with a completed scan for the current file revision. When the test instance reconnects, compare one existing photo's journal result with the result on the same preview in isolation.

### Grouping calibration

Measured on 2026-11-28 on the owner's test instance: 377 faces in groups, all pairs of faces of one owner from different photos, cut into distance bands of 0.05 from 0.10 to 0.90, with 10 random pairs per band and 25 in the bands from 0.35 to 0.75. The owner labelled all 280 pairs on a page that showed the two faces and their photos without the distance: 134 the same person, 4 different people, 142 with at least one detection that is not a face. A face counts as real when a pair labelled same or different holds it; 108 of the 242 faces shown are real, and 134 appear only in pairs labelled not a face.

- **False detections come from the contrast retry.** The first pass at 0.9, run again on the stored previews, finds a face on 73 of the 100 photos with real faces and on none of the 103 photos whose faces were all false: every false face was found by the retry at 0.6. The retry also finds the real faces of the other 27 photos. Their best scores overlap: the false ones spread from 0.60 to 0.90, the real ones lie mostly from 0.78 to 0.90 (2 of 27 below 0.70). The box size overlaps too (median longer side 7% of the frame for false faces, 16% for real ones).
- **Distances of the same person reach 0.75.** Same-person pairs lie from 0.11 to 0.75 in the sample (38 of 134 above the present 0.45). Weighted by the real size of each band, about 59% of all same-person pairs on the instance lie above 0.45, 43% above 0.55 and a third above 0.65; the band from 0.70 to 0.75 alone holds about 740. The four different-person pairs lie from 0.77 to 0.90. The instance holds few people, so the sample does not show where different people begin.
- **Grouping splits the same person even when the faces are close.** Of the same-person pairs, 20 of 40 under 0.30 are in two groups, 48 of 57 from 0.30 to 0.45, and 37 of 38 above 0.45. The threshold explains only the last; the rest come from matching only the oldest face of each group and from the margin of 0.06 over the second group, which starts a new group once a person has two.
- **Detection signals other than the score do not separate.** On the photos where only the retry finds faces, the colourfulness of the frame (median 58 for false faces, 62 for real ones) and the landmark geometry of the best detection (eye spacing, eye tilt, eye to mouth height, each relative to the box) overlap. The best score does: false faces 0.62 to 0.83 (10th to 90th percentile), real ones 0.78 to 0.90. The childhood CR2 for which the retry was added scored 0.694, so a fixed limit near 0.8 would lose it.

Rules replayed on the same 242 faces, on vectors recomputed locally from the exported previews (within 0.003 of the stored distances), in the order of the face ids. The present rule joins 29 of the 134 same-person pairs, as the instance did (30), which validates the replay. No rule below joins any of the four different-person pairs; with so few, that says little.

| Rule | Same-person pairs joined | Groups holding real faces | False faces inside those groups |
|---|---|---|---|
| Present: oldest face, 0.45, margin 0.06 | 29 | 56 | 1 |
| Nearest face of a group, 0.50 | 117 | 15 | 8 |
| Nearest face of a group, 0.60 | 129 | 8 | 38 |
| Mean of the three nearest faces of a group, 0.55 | 121 | 15 | 4 |
| Mean of the three nearest faces of a group, 0.60 | 123 | 12 | 4 |
| Centroid of a group, 0.55 | 124 | 11 | 67 |
| Mean of the three nearest, 0.55, retry faces only from score 0.75 | 120 | 13 | 2 (39 false faces kept of 134) |

The nearest single face chains false faces into people as the limit rises, and the centroid is unstable. The mean of the three nearest faces joins nearly as many pairs and stays robust to false faces.


### Grouping fix and the retry setting

Planned and built on 2026-11-28 from the calibration above. Decided on 2026-11-28: the retry setting defaults to 0.75; the one-time rescan after the upgrade is accepted; the limit starts at 0.50 until the export and the replay run on an instance with more people. Built as planned, except: no HNSW index, as a new face is compared with every grouped face of its owner, which keeps the rule exact and is cheap at a home library's size; no separate button: changing the setting regroups every owner, and the migration sets `face_settings.regroup_pending`, which the application turns into a regrouping of every owner at its next start. The ML service also reports `faces.scores`, and the application does not use a face service without it, so a rescan never runs against a service that drops the scores. A face scanned while a regrouping computes keeps the group the scan gave it until the next regrouping.

1. **The ML service reports how each face was found.** `POST /faces` adds `score` (the detector's confidence) and `retry` (found only by the contrast retry) to each face, and `/health` reports the retry's floor under `faces`. The retry keeps running at `ML_FACE_FALLBACK_SCORE` (0.6 by default), which becomes the floor of the setting below. The fields are additive, so an older application ignores them; the face model identifier does not change, so existing vectors stay valid.
2. **Schema** (migration 00048): `photo_faces` gains `score real`, `retry boolean` and `manual boolean NOT NULL DEFAULT false`. A move or an ignore sets `manual` on its face, a merge on the faces of both groups. A face without a group is either ignored (`manual`) or left out by the setting (not `manual`). Until now a face has had no group only when its owner ignored it (the worker always assigns one, and a merge moves the faces before deleting the group), so the migration sets `manual` on every face without a group. Earlier moves and merges cannot be told from automatic assignments; naming a group before the upgrade keeps it. A single-row `face_settings` table holds `retry_min_score`.
3. **The setting.** On the administration page, next to the other ML settings: the least confidence a face found by the contrast retry needs to be grouped, from the service's floor to 0.9. Faces under it are kept with their vector but get no group, so changing the setting regroups without sending a photo to the service again. Faces found by the first pass are not affected.
4. **The rule.** A new face joins the group whose three nearest faces (fewer if the group has fewer) have the smallest mean distance, if that mean is under the limit; otherwise it starts a group. A group that already holds a face of the same photo is skipped. The margin over the second group is dropped. Only faces with a group count, and only those of the same owner and model. For a new face the candidates are the 50 nearest grouped faces of the owner, through an HNSW index on `photo_faces.embedding` (`halfvec_cosine_ops`). The limit is 0.50 unless an instance with more people supports 0.55: replayed with the same-photo rule, 0.50 joins 110 of 134 pairs with 2 false faces in people's groups, 0.55 joins 121 with 4.
5. **Regrouping.** A River job per owner (unique, queue `people`) runs after the migration, after a change of the setting and from an administrator's button. It loads the owner's face vectors into Go (about 0.5 KB each), computes the groups there, and writes them back under the owner's advisory lock in one short transaction that first checks no face changed meanwhile. It clears the group of every face that is not `manual` and not in a named group, deletes groups left with no face and no name, and assigns the cleared faces again in face id order by the rule. Manual edits and named groups stay as they are and act as anchors.
6. **Faces scanned before the change** have no score. The migration deletes the scan records of photos with faces, none of them in a named group or manual (ignored faces included), so the face job scans them again with scores; photos with a named group keep their faces, which count as first-pass faces.
7. **Tests:** Go tests for the rule on fixed vectors (a split person joins, two people stay apart, a lone false face does not chain), for regrouping keeping manual faces, ignored faces and named groups, for the migration marking existing ignores, for the setting leaving out and bringing back retry faces, and for the migration's rescan set; the fake ML server returns `score` and `retry`. Strings in all ten languages.

Open before the limit is fixed: the four different-person pairs do not show where different people begin, so the export and the replay run on an instance with more people first.

A person has an address of their own, `/people/<id>`, with the breadcrumbs "People / Name" in place of a button back (decided on 2026-12-02), so that the browser's Back and a reload keep the person.

Decided on 2026-12-02: people look like albums. The list shows cards with the face as the cover, the name and the number of photos, and a person's page is the photo grid of the other pages, through a `person` filter of the timeline queries (`GET /photos?person=`), which keeps archived photos as an album does and was refused with a device token until 2026-12-09, when the user asked for people on the phone (reads only; corrections stay in the browser). Corrections moved from buttons under each photo to the selection bar, "Move to another person" and "Not this person", which act on the person's faces on the selected photos (`photos` of `POST /people`); renaming and merging are in the menu of the page header. The other choices were buttons in the viewer and a separate tab of cut out faces. Checked in backend tests and with a script in a headless browser on the development stack, with made-up faces; the browser test passes but has no step for People. A check by hand is left.

## 27. Manual rotation

**Status:** built on 2026-11-28 as planned below, with backend tests (`rotate_test.go`, the rescan in `people_test.go`, `TestRenderPreviewsKeepsTheRotation`, `TestRotatePreviews`) and a step in the browser test. Not checked yet on a real photo on its side with faces. Two details found while building: a thumbnail read from its file in one pass cannot be turned in place, so its pixels are copied to memory first (`media.rotated`); and the viewer now puts the preview version in its preview addresses, so a turned preview is not taken from the browser's cache. A hidden version whose preview cannot be read is turned by the render from the original that follows. The face, search and hash jobs read a preview outside any lock, so each keeps its result only if `preview_version` is still the one it read, and skips photos whose files are not turned yet (`preview_rotation <> rotation`); a render that finds the photo turned meanwhile snoozes and renders again without using up an attempt (`TestFaceScanOfAPhotoTurnedMeanwhile`). Album covers and public album pages have no preview version in their addresses, so a browser may show their old orientation until its cache expires.

Decided on 2026-11-28: a turned photo zooms into its viewer preview rather than the original, and its Live Photo motion plays as filmed; the download stays the unchanged original; rotating several photos from the selection bar comes later; videos are left out; a library file edited outside the application resets the rotation, as the new file shows how it was saved.

A photo whose camera wrote no orientation, or a wrong one, such as a scan or a photo taken facing down, shows on its side. The owner turns it in the viewer by 90 degrees at a time, and the faces, the search vector and the similar photos follow.

1. **Stored, not written.** `photos.rotation` (0, 90, 180 or 270, clockwise, on top of the EXIF orientation) and `photos.preview_rotation`, the rotation the preview files on disk were made with. The original is not changed: library folders are read-only, the SHA-256 identifies the file. A photo and the versions hidden under it (its RAW, the original of an edited copy) turn together, through the recursive `photo_links` queries in `photos.sql`.
2. **Previews.** Processing passes the photo's rotation to the renderer for photos only (video posters also go through `renderFrom`), turns the viewer image before encoding, swaps the `width` and `height` it saves for 90 and 270, and sets `preview_rotation`. It reads `rotation` when it runs, so a later render (a change of settings, a restore) keeps it.
3. **Rotating.** `POST /photos/{id}/rotate` with `{"degrees": 90 | 180 | 270}`, by the owner only; 409 for a photo still processing, 404 in the trash. Under a per-photo lock (`pg_advisory_xact_lock` with two keys, as the one-key form holds owner ids): the new rotation is saved for the chain, the existing viewer preview is turned by `rotation − preview_rotation` and the grid preview made from it (no decode of the original, so the grid changes at once), `preview_rotation`, the size, `preview_version` and `updated_at` move, the perceptual hash is made again, the photo's search vectors are deleted so the embedding job makes new ones (until then the photo is missing from search by description if the ML service is offline), and the photo is marked for a face rescan. A `render_previews` job then renders from the original under the same lock, so turning four times does not lose quality.
4. **Faces after a rotation.** The stored boxes turn with the photo at once. `face_scans.rescan` marks the photo, whatever its scan state: completed with faces, with none (the usual case for a photo on its side), or failed. The face worker picks such photos and runs a rescan branch of its own: each new detection is matched to a stored face of the photo by box overlap, an IoU of at least 0.3. Measured on 2026-11-28 on 25 viewer previews of the test instance turned by 90, 180 and 270 degrees: of the 78 faces found upright, 57 were found again after the turn (a face on its side is often missed, which is why the turn matters), and their overlap with the stored box turned the same way ran from 0.21 to 0.90, median 0.69; 0.5 would have kept 49, 0.3 keeps 55. A matched face keeps its id and takes the new box, vector, score and retry; it keeps its group if it is `manual` or in a named group, and otherwise goes through the grouping rule again. A new detection with no match goes through the rule. A stored face with no match is deleted unless it is `manual` or in a named group; those stay with their old vector and are listed by the photo's scan lookup in Logs → ML. The scan row is updated, never deleted (deleting it cascades to the faces). A photo error during a rescan clears the flag and keeps the faces. The scan lookup reports `waiting` while a rescan is pending.
5. **Viewer.** Rotate left and right buttons for the owner, next to the other actions.
6. **Tests:** rotation of previews and dimensions across a re-render; the API's permission, validation, 404 and 409; two rotations in a row; a RAW + JPEG chain turning together; the stored boxes turning; the rescan branch (matched automatic, matched manual, new, unmatched automatic, unmatched manual, a photo with no faces before, a photo error); the embedding and hash made again; a browser test step that rotates a photo and checks the grid preview's orientation.

## 28. Comparing photos

**Status:** built on 2026-11-29, frontend only (no API change). Checked with type checking and a temporary harness page in Chrome (zoom, pan, slider, blink, keys, phone width). Checked by hand by the maintainer on 2026-12-02; the browser test does not cover it.

Decided on 2026-11-29: a comparison window shows two or three photos at once, as the page of similar photos asked for a way to see the candidates together and the same tool helps with any photos, such as frames of a burst or an edit against its original.

- **Modes.** Side by side (two or three photos; stacked on a phone), a slider that wipes the second photo over the first (exactly two), and blinking between two. The slider is written with pointer events and a hidden range input for the keyboard, with no new dependency.
- **One zoom.** Wheel, trackpad pinch, touch pinch and drag move every pane together (`lib/compareZoom.ts`); a double click toggles 3x. Once the zoom passes 1.5, the original is laid over the viewer preview for JPEG, PNG and WebP photos that the owner has not turned; a RAW or HEIC stays on its preview, which is 2048 px by default.
- **What differs.** Under each photo are its size in pixels, bytes and date; a value that is not the same on all of them is bold. A note appears when the framing differs, since the slider and blinking align photos by their centres.
- **Where.** `components/PhotoCompare.vue` (window), `CompareImage.vue` (one photo with the shared zoom). Opened from the page of similar photos (a "Compare" button per group; in a group of more than three, chips pick which to compare, and a "Keep this one" button sets the group's choice) and from the selection bar of every photo page when two or three photos are selected. The window never changes anything: trashing stays the page's confirmed "Keep the chosen one" action. Resolving from a general selection was not built, as `POST /similar/resolve` accepts any photos of the owner and moves their albums and tags.
- **Keys.** `1`–`3` choose the photo to keep (similar page), `B` or Space switches in blink mode, `+`, `-`, `0` zoom, Esc closes.


## 29. Device tokens and QR pairing for API clients

**Status:** built on 2026-11-30, with backend tests; the profile dialog was driven in Chrome on the development stack on 2026-12-01 (QR, code and countdown, pairing, list, revoking, a phone-sized screen). A client built against it paired and uploaded in a simulator; not yet checked with a real phone.

Decided on 2026-11-30: a phone or any other client that is not a browser needs its own credential. WebDAV app passwords are Basic credentials tied to the WebDAV tree, and cookie sessions are for browsers, so a client that uploads in the background gets a token of its own that the owner can revoke.

- **Tokens.** A device token is 32 random bytes in base64url, shown once and stored as a SHA-256 hash, like session tokens. It lives in `app_passwords` with two new columns, `kind` (`webdav` or `device`) and `platform` (migration 00050); every WebDAV query filters on `kind = 'webdav'`, and the device queries are in `db/queries/devices.sql`. No expiry at first; since improvement 38 a phone idle for 90 days stops working. The owner revokes a device in the profile. At most 20 per user, and a disabled user's tokens stop working. `last_used_at` moves at most once a minute.
- **Pairing.** In the profile, "Connect a phone" (`POST /me/devices/pairing`) makes a code `xxxx-xxxx`, valid for 5 minutes and usable once, stored hashed; a new code replaces the user's earlier one. The dialog shows it as text and as a QR drawn on the server with the `boombuler/barcode` library already used for two-factor sign-in. The QR holds `magellanica://pair?c=<code>&u=<address>`, with the page's address and `PUBLIC_URL` when they differ, to be tried in order. `POST /devices/pair` with `{code, name, platform}` and no session returns the token. Wrong codes are limited by one counter for the whole server (five wrong codes lock pairing for a while), because the application has no client-address logic.
- **Scope.** `authenticated` stays cookie-only. The wrapper `deviceOrSession` also accepts `Authorization: Bearer` and is used only on `GET /me`, `GET` and `POST /albums`, `POST /photos/check`, `PUT /device/files`, and, since 2026-12-01, the reads of a library view: `GET /photos`, `/photos/months`, `/photos/shared`, `/photos/shared/months`, `/photos/{id}`, its previews, original, video, motion and copy, and `GET /albums/shared` and `/albums/{id}`. Since 2026-12-09 also search by description (`GET /search`, `/search/status`), the owner's people as reads (`GET /people`, a face's thumbnail, the `person` filter of the timeline queries) and favorite marks (`POST /photos/favorites`, the `favorites` filter); changing people stays with the browser. A read answers as the owner's browser would, through the same visibility rules (own photos, shared ones, nothing in the trash). A token cannot change a photo, passwords, two-factor settings, tokens, sharing, the trash or the administration, so a stolen phone can add photos but not remove them; it can read the library, which is the price of a library view, and the owner revokes it in the profile. A Bearer request that fails never falls back to a cookie, and Bearer needs no CSRF protection.
- **Raw upload.** `PUT /api/v1/device/files?name=…&album=…` takes the file as the body, so a client can send it straight from disk (a background upload task sends only a file, and multipart would need a second copy). It goes through the ingest path with bulk priority and does not restore a photo from the trash or a purged one: the answer is 200 with `photo: null` and `status` `trashed` or `purged`.
- **Is this file needed.** `POST /photos/check` takes up to 500 SHA-256 hashes and answers `present`, `trashed`, `purged` or `missing` for each, with the same lookup that ingest uses, so the answer cannot disagree with an upload.
- **Interface.** A "Phones" section in the profile lists each device with its name, platform, creation and last use, and revokes it after a confirmation; strings in all ten languages.

Left: tags, favorites and the people pages for tokens if a client needs them, resumable uploads for files up to 4 GB, a Live Photo in one request, a `created` header for files without dates, and the device name in the activity journal.

## 30. Shared content without a page of its own

**Status:** done on 2026-12-02; checked in backend tests, the browser test, with a script in a headless browser on the development stack, and by hand by the maintainer.

Decided on 2026-12-02: the "Shared with me" page is removed, as the timeline already shows shared photos and the albums page can show shared albums.

- **Albums.** A "Mine / All" switch, saved for the user apart from the timeline's (`users.albums_include_shared`, migration 00051) and on by default. "All" adds the albums shared with the user, with their owner and without the actions of an owner. The breadcrumbs of any album read "Albums / Name".
- **Marks.** In the timeline and other library lists, another user's photo carries a "shared" mark. The user's own photos that are shared carry none, as that would need a join in every list.
- **API.** `/photos/shared`, `/albums/shared` and the `sharedIncludesAlbums` setting stay; the interface no longer shows the setting. `/shared` in the interface leads to the albums page.

## 31. Faces only in chosen albums

**Status:** built on 2026-12-02; checked in backend tests, the browser test and with a script on the development stack, with faces inserted by hand, and confirmed working by the maintainer.

A photographer of sports events does not want the faces of those photos in People, and wants faces found only in some albums.

Decided on 2026-12-02:

- **Each user's own setting**, in the profile, as People are private to their owner: faces are found everywhere (the default) or only in the photos of the albums the user marks. Only the user's own albums can be marked. A photo in at least one marked album counts.
- **Only a list of albums to include.** A list of albums to leave out was not taken: a new photo could be scanned before it is put into such an album.
- **Faces already found elsewhere are hidden, not deleted.** They leave People and take no part in grouping, and come back with their names and corrections when the photo is in a marked album again or the setting returns to everywhere.

Storage is `users.faces_in_albums_only` and `albums.find_faces` (migration 00052). One condition, written in the view `visible_photo_faces` and in the scan's eligibility (`ml/people.go`), covers both: every reader of faces goes through the view, and the scan picks, rechecks and reports a photo through the eligibility. A photo added to a marked album is scanned by the next periodic job. A person whose faces are hidden meanwhile does not attract new faces, so after they return one person can be in two groups, which a merge joins. The administrator's face log counts all scans made, hidden ones included. The API is `GET` and `PUT /people/scope`.

## 32. The viewer's star does not blink

**Status:** planned, proposed on 2026-12-02.

Swiping to another photo in the viewer makes the favorite star blink: whether the photo is a favorite comes only with `GET /photos/{id}`, and the button is hidden until it does (`favorite` in `PhotoViewer.vue`).

Proposed: draw the star at once as an outline, and fill it when the answer says the photo is a favorite. To settle while building:

- A click before the answer must not set a wrong mark.
- Where the answer carries no mark, the button must still not show, without bringing the blink back.
- The archive action waits for the same answer; check whether it makes the top bar move too.

## 33. Albums others can add to

**Status:** built on 2026-12-02; checked in backend tests, the browser test and with a script in a headless browser on the development stack, WebDAV requests included. A check by hand, with a sync app on a phone, is left.

Sharing was read-only for recipients (see [decisions](architecture.md#decisions)). The owner of an album can let chosen users add their own photos to it, and those users can remove what they added. Ownership of the album and ownership of each photo stay separate.

Decided on 2026-12-02:

- **The right** is given to each recipient of a direct share. A share with all users cannot carry it.
- **Notice.** An album that others can add to shows at its top that it is shared and, when it has a working link, open by public links. A contributor is told there that those who see the album in the application can download the originals, with their GPS data; public links give previews only. Changed on 2026-12-03 (section 34): only the owner downloads originals, and the notice says so.
- **Public links** of the owner include the added photos.
- **The owner and other users' photos.** The owner cannot remove them from the album for now, as there is no need yet. The owner can use one as the cover.
- **Uploading.** A contributor can upload straight into the album, both in the web interface and over WebDAV.
- **A disabled contributor** (accounts cannot be deleted): the photos stay, and their author is marked as disabled.
- **The right to add taken away:** the photos stay, and the contributor can still remove them.
- **Access to the album taken away:** the contributor's photos leave the album for everyone, its public links included, and return if the access does, so that nobody is shown in an album they cannot see or take their photos out of.

Accepted consequences: the owner has no way to take one unwanted photo of another user out of the album, apart from taking that user's access away, which hides all of their photos, though not those of a disabled user who still has the share until it is removed. A contributor learns of a public link made later only on opening the album, also when a WebDAV folder keeps filling it.

### As built

The plan was followed, except that the membership rule is repeated in each query as `album_visible_to(a, p.owner_id, false)` for another user's photo, with no view, as every reader already has the photo and the album. Storage is `album_shares.can_add` and migration 00053. A user who can only look at an album and has no photos in it still gets 404 on removing.

Speed was measured on 2026-12-02 in the test containers on the Mac, with 100,000 photos of one user, 20,000 of another and an album of 13,000, 3,000 of them the other user's (medians of 9 runs, before → after): the timeline with shared photos 52 → 57 ms; its month counts 124 → 137 ms for the album owner and 747 → 473 ms for a recipient; the first page of the album 9 → 6 ms; its month counts 53 → 88 ms, the added cost of asking about each added photo, and with 3,000 more photos listed; the lists of 20 albums 300 → 57 ms. Not measured on the NAS.

### Plan

1. **Membership and rights, in the database.** A migration adds `album_shares.can_add` (false by default) and a view of the album memberships that count: those whose photo belongs to the album's owner, or to a user who can see the album (`album_visible_to`, not as an administrator). Every reader of `album_photos` that shows an album goes through the view: `photo_in_visible_album`, the counts and covers in `albums.sql`, the album filter of the lists in `photos.sql`, and the public list and photo in `album_links.sql`. Rows are never deleted when access goes. The choice of albums for faces already takes only the owner's photos. The down migration deletes the memberships of other users' photos, which the earlier code would show without checking access.
2. **Writing.** `AddPhotosToAlbum` takes the user's own photos into an album they own or can add to. `RemovePhotosFromAlbum` removes only the user's own photos, from their own album or one they can see, so the owner no longer matches other users' rows. The cover stays the owner's choice, among the memberships that count. Renaming, deleting, sharing, links and the faces mark stay with the owner.
3. **API.** The list of an album's photos, its month counts and its camera, lens and kind choices stop being limited to the album owner's photos: `timelineFilter` replaces the user with the owner, and the queries in `photos.sql` ask for `p.owner_id`, so added photos would not show. With an album they select by the counted memberships instead; a tag filter still finds only the owner's photos, in the owner's own album. Previews, originals and videos, public ones included, already find files by the photo's owner. The sharing of an album reports and changes the right of each recipient; removing a share removes it. An album says whether the user can add to it, whether others can or have, and, to the owner and those who can add, whether it has a working public link. `POST /photos?album=` and the upload of API clients accept an album the user can add to; one whose right is gone answers 404, as a deleted album does. The list of logins that names the authors of photos includes disabled users, marked as such, as today it leaves them out; the choice of recipients still does not offer them.
4. **WebDAV.** A folder can be linked to an album the user can add to. While the right is gone, uploads into the folder still reach the user's library and are not added, and the profile shows the link as inactive. The profile also marks a linked album that has a public link.
5. **Interface.** A switch per recipient in the share dialog of an album (replaced on 2026-12-07 by one "Can add photos" field and a setting for everyone who sees the album; the album's owner can now remove anyone's photo from it, see [architecture](architecture.md#decisions)). For a contributor: upload and drop on the album page, "Add to album" and the upload dialog listing the album, and removing their own photos. The notice at the top of the album. "Set as cover" for the owner on another user's photo, which today cannot be selected. "(account disabled)" after the author's login. New strings in all ten languages.
6. **Documents and checks.** Update the decisions on sharing and on a recipient's rights in `architecture.md`, WebDAV albums and public links in `architecture.md` and `deployment.md`, and OpenAPI. Backend tests of the permission predicate: a third recipient sees an added photo; losing access hides it from lists, counts, the cover, the original and public links, and regaining it brings it back; losing the right alone does not; a disabled contributor's photo stays; nobody can add or remove another user's photo; uploads without the right, over the web and WebDAV. A browser test step with two users. Measure the album and timeline lists before and after the view.

## 34. Videos without metadata, and a choice of download

**Status:** done; built on 2026-12-03 and checked in backend tests and the browser test. Checked by hand with a real iPhone video on 2026-12-07. On the public demo only the setting of the cache limits was checked.

A public link plays the original of a video until its H.264 copy is ready (`getPublicVideo` in `internal/api/links.go`), and copies exist only with the transcoder and only for HEVC, VP9, AV1 and HDR. An iPhone video in H.264 never gets one. A video file keeps its container metadata: the place where it was shot (`com.apple.quicktime.location.ISO6709`, `©xyz`), the phone's make and model, the time. Section 13 accepted this; it was found again by a security review on 2026-12-03, as the public page promises no places and no camera details.

Decided on 2026-12-03:
- **Public links never serve an original video.** They serve a version without metadata: the H.264 copy when it is ready, as copies are made with `-map_metadata -1`, and otherwise a clean version described below.
- **Signed-in users choose what they download.** The viewer's download button becomes a menu: for a video, the original or the version without metadata; for a photo, the original or the viewer preview, which carries no EXIF.
- **Without the transcoder** the version without metadata is a repackaging, not an encoding: it loses nothing and keeps the codec, so HEVC still plays only where the browser can.
- **It is made on the first request** for it, not ahead of time; the visitor sees the poster with "The video is being prepared" meanwhile.
- **Only the owner gets an original**, administrators included. Others download a photo's viewer preview and a video without metadata, play videos and motion without metadata, and zoom into the preview. This changes the notice of section 33.

### As built

As planned, with these choices: plan step 2's job is queued only by a request, not by a sweep (decided above); the version without metadata of a Live Photo's motion belongs to the photo, as its copy does; the first request answers 503 with `Retry-After`, and a version that could not be made 404. Others than the owner get 403 for `/original` and `variant=original`, also through a device token. The viewer waits for the version as it waits for a copy (`cleanVideo` on the photo, `POST /photos/{id}/copy` queues it); the public page asks for the video once and looks at the list every few seconds. Checked with ffprobe and exiftool on 2026-12-03: `-map_metadata -1` drops the format and stream tags (place, make, model, handler name, encoder) and zeroes the dates, and keeps the rotation; ProRes with PCM sound repackages into MOV, checked with Homebrew's ffmpeg, not the image's smaller build: the image is left to the check by hand. Downloads that ffmpeg repackages run two at a time, the others waiting, as each reads a whole video. Decided on 2026-12-03 after the first build: the stored versions are a cache with limits, `CLEAN_CACHE_MAX` (20G) with the versions played longest ago making room, and `CLEAN_MIN_FREE` (1G) left free on the disk, so that they cannot fill it, as the public demo's 5 GB would be; a configurable upload limit for the demo was left out, as Cloudflare's free plan already caps a request at 100 MB.

### Plan

1. **The clean version.** The application's own ffmpeg repackages the video without encoding: `-map 0:v:0 -map 0:a:0? -c copy -map_metadata -1` with the stream metadata off too, `-map_chapters -1`, `-fflags +bitexact`. It loses nothing and keeps the codec. Mapping only the first video and audio streams drops the timed metadata tracks of an iPhone (`mebx`); the rotation is side data of the stream and stays. It is written as MOV, which takes everything the application accepts (ProRes, PCM sound, MJPEG), and served as `video/mp4` as `getVideo` does with originals. The application's ffmpeg gains the `mov` muxer (`deploy/Dockerfile`, `FFMPEG_OPTIONS`). The exact options are checked with ffprobe (`-show_entries format_tags:stream_tags`: no `location`, `make`, `model`, `encoder`), on a transcoder copy as well, which the plan relies on being clean.
2. **Public playback, from a stored file.** Seeking needs a file: `storage.Layout.Clean(id)`, `<id>-clean.mov` in the cache next to the copy, written to a temporary file and renamed into place. A job `clean_video` on a queue of its own with one worker, so that a remux of 4 GiB does not hold up photo processing (`WORKERS=1` on the demo); unique per photo while waiting or running. `ingest.Purge` and `ReplaceInPlace` delete it with the motion and the copy. Open question 2 says when it is queued.
3. **Public links.** `getPublicVideo` serves the H.264 copy when it is ready, else the clean version, else answers 404 and queues the job. The public list marks a video whose version is not ready, and the page shows its poster with "The video is being prepared" until it is. Never the original.
4. **Downloads for signed-in users.** `GET /photos/{id}/download?variant=original|clean|preview` with `Content-Disposition: attachment` and the original's name with the right extension (`IMG_0001.mov`, `IMG_0001.webp`). `clean` for a video is always the full-quality remux, never the transcoder's copy, which is scaled to 1080: ffmpeg streams it straight into the response (fragmented, `-movflags frag_keyframe+empty_moov`), as a download needs no seeking, so nothing waits and nothing is kept. `preview` for a photo is the viewer preview. The existing `/original` stays for the zoom and other clients.
5. **Interface.** `PhotoViewer.vue`: the download icon opens a menu of two items; the "cannot play" panel's button too. `PublicAlbumView.vue`: the waiting state. Strings in all ten languages.
6. **Documents and checks.** `architecture.md` (video copies, public links), `deployment.md` ("Public links to albums" says what a visitor gets), section 13 here, OpenAPI, CHANGELOG. Backend tests: a public video never answers with the original's bytes; the clean version has no location tag (a fixture with one, made by `generate.sh`, with the import count in `frontend/e2e/main-flow.mjs` updated and the photo fixtures restored after `make fixtures`); a ProRes clip remuxes; the download names and variants; a user who cannot see the photo gets 404. A step in the browser test for the menu. A check by hand with a real iPhone video, read with `exiftool -G -a` for `GPS`, `Location`, `Make`, `Model`.

### Open questions

1. **Without the transcoder** (the default, and the public demo): the remux above, which is repackaging, not encoding, so HEVC still does not play in some browsers; or only the transcoder's H.264 copy, with videos left out of public links where there is none; or an H.264 encoding on the CPU (`libx264`, GPL-2.0-or-later, heavy on an N150 and on one vCPU).
2. **When the public version is made:** by a periodic sweep over videos in albums with a working link, like `QueueMissing`, plus the first public request (recommended, as a hook on every way into an album would miss some); or only on the first request; or for every video at processing, which doubles the space of videos in the cache.
3. **Who may download the original** of another user's photo: everyone who can see it, as now (recommended); or only its owner, which also turns off the zoom into originals for others, makes `/video` play the clean version, needs the same for WebDAV and device tokens, and changes the notice of section 33.

## 35. Find by file name, and sort by date added

**Status:** done; checked by hand on 2026-12-07.

After a large import the new files are hard to find, as the timeline sorts by capture date. Decided on 2026-12-07: a "date added" order and a file name filter, both in the timeline; a filter by format is left out.

- **Order.** A switch in the timeline between capture date and date added, kept in the address. By date added the list is one piece, newest first, with no scrubber and without the memories strip; since 2026-12-07 it has a title for each month photos were added in. The date filters stay on the capture date. A query of its own, ordered by `created_at` and `id` with indexes like those of the timeline, so that the timeline's order keeps its index.
- **File name.** A field among the filters, matching a part of the name without regard to case, with `%`, `_` and `\` taken literally, as camera names are full of underscores. A hidden file of a pair, such as the RAW under its JPEG, finds the item it is under. The month, type, camera and lens counts follow the filter. The field waits for a pause in typing.
- **Not now.** A trigram index (`pg_trgm`): a scan is taken to be fast enough for a home library, to be measured on a large one.
- **Checks.** Backend tests for the escaping, the case, the order across pages and the counts; a step in the browser test.

## 36. Resumable uploads

**Status:** built on 2026-12-11 in the server and both apps, and checked on the development stack with an iOS simulator and an Android emulator through a connection that was cut.

A paired phone sends a file in one `PUT /api/v1/device/files`, so a broken connection starts it again from the beginning, a video over about 100 MB cannot pass Cloudflare, and a long upload does not fit the time Android gives a background worker.

Decided on 2026-12-11:
- **The protocol is [tus 1.0](https://tus.io/protocols/resumable-upload)**, served by [tusd](https://github.com/tus/tusd) (MIT) inside the application. It is a standard, and tusd handles offsets, locking and half-received chunks; an own protocol would have had to.
- **WebDAV stays whole-file.** Resumable uploads to S3 buckets (multipart) are the apps' own work and need nothing here.

- **In the apps, files under 20 MB keep the single `PUT`.** A larger one is sent in one `PATCH` at home and in chunks of at most 50 MB away from home, so that Cloudflare accepts them.
- **`RESUMABLE_UPLOADS=false` turns the routes off**, as on the public demo, where Cloudflare's limit on a request is what keeps large files out.

### Plan

1. **Transfer only.** `POST /api/v1/device/uploads` and `HEAD`, `PATCH`, `DELETE /api/v1/device/uploads/{id}`, authenticated as `PUT /device/files` is. tusd's `filestore` under `library/tmp/uploads`, on the originals' file system, with a lock in memory (one process). Download, concatenation, deferred length and tusd's CORS are off; the largest size is that of an upload now.
2. **Owner.** The server writes the user's id into the upload's metadata, over anything the client sent, and answers 404 to another user for every method.
3. **Finish** is a call of its own, `POST /api/v1/device/uploads/{id}/finish` with the name, the SHA-256 and the album: the file is checked against the hash and added as `PUT /device/files` adds it, with the same answer, and the upload is removed. It can be repeated after a failure; after a lost answer it says 404 and the phone asks `/photos/check`. tusd's own hook is not used: it runs once, inside the last `PATCH`, and a client that left during it could not run it again.
4. **Limits.** A user has at most 20 unfinished uploads of 20 GB together. The daily cleanup removes those not written for 14 days.
5. **Older servers** answer 404 to the creation, and the phone falls back to the single `PUT`.
6. OpenAPI, `deployment.md`, `CHANGELOG.md`; backend tests, including a `PATCH` cut halfway and another user's token.

## 37. HTTPS from the application itself

**Status:** built in the server on 2026-12-13 and checked in backend tests; the documented TrueNAS YAML serves it on port 10304 without Caddy; the compose files keep Caddy.

A phone should reach a server only over HTTPS, including at home. Today HTTPS comes from a proxy next to the application. With Caddy's local CA the server's certificate lives 12 hours, so a phone that remembers its fingerprint has to be asked again after each renewal unless the CA is installed on it. An application that serves HTTPS itself works the same with Compose, a custom app and an app catalog such as TrueNAS's, without a second container.

Decided on 2026-12-13:
1. **A second listener, off by default.** `HTTPS_ADDR` turns it on. The HTTP listener stays, for health checks, proxies and tunnels, so an installation whose settings do not change, the public demo among them, behaves as before.
2. **Certificate from files** (`TLS_CERT_FILE`, `TLS_KEY_FILE`), such as one chosen in TrueNAS. Without them the application creates a self-signed certificate (P-256, long life, `serverAuth`) once and keeps it in the folder named by `TLS_DIR`: a mounted volume outside the library, so the certificate survives a restart and the private key is not in the library's shares and snapshots. `TLS_DIR` has no default, as a certificate in the container's own files would change with every new container. With HTTPS on and neither the files nor `TLS_DIR`, or no usable certificate, the application stops with an error. `deploy/compose.yaml`, `deploy/compose.image.yaml` and the TrueNAS YAML of [deployment.md](deployment.md) get the variables, the volume and the port together.
3. **A changed file is loaded without a restart.**
4. **The pairing QR carries the certificate's SHA-256 fingerprint** (`f`), only when the request that starts pairing reached the application's own TLS listener (`r.TLS != nil`), not by the scheme of the address the browser sends. Behind a proxy or a tunnel the application cannot know which certificate the phone will see, and adds none. A phone uses the fingerprint only for a certificate the system does not trust, so an address with a public certificate keeps working. Apps that do not know `f` ignore it.
5. **The pairing QR carries only `https` addresses.** With none, the page says to open the site over HTTPS or to set `PUBLIC_URL`.
6. A proxy such as Caddy remains for a real domain with a public certificate and for browsers, which warn about a self-signed one.

When a self-signed certificate is replaced, its fingerprint changes and each phone has to accept it again. The apps must say so clearly instead of only pausing the backup.

Checked on 2026-12-13 in Safari and Chrome, which let a visitor past the warning, and in an iOS 27.2 simulator: pairing with the fingerprint and a background upload work with the certificate the application makes, which is valid for ten years. Not yet on a real iPhone.

## 38. Paired phones: leave on removal, expire when idle

**Status:** the server is built on 2026-12-15, with backend tests; the web profile shows each phone's expiry (built, type-checked, not yet driven in a browser). The apps are not changed yet: leaving on removal, the warning before the end, and the message for an expired phone.

A device token (improvement 29) has no end: it works until the owner revokes it in the profile, and removing the server in the app only forgets it on the phone. The plan:

- **Leave from the phone.** `DELETE /api/v1/device`, Bearer only, deletes the row of the token that sent it and answers 204; the cookie does not reach it. When a phone's user removes a Magellanica server in an app, the app calls it first, with a short timeout, and removes the server either way: a failed call is told to the user, who can disconnect the phone in the profile.
- **A lost phone** is disconnected in the profile, which lists each phone with its name, platform and last use. The deployment guide and the privacy policy say so.
- **Expiry by inactivity** (to decide): a token not used for a set time stops working, counted from `COALESCE(last_used_at, created_at)`. A phone that backs up regularly never meets it. The server tells a device its window in `GET /me`; the app keeps the time of its last contact and warns before the end, because a phone that cannot reach the server cannot be warned by it. The profile shows when each phone would expire. An expired or revoked phone is told to pair again; the apps already pause a storage that answers 401.

Decided on 2026-12-15: the window is 90 days; only phones expire, not WebDAV app passwords, which third-party sync apps cannot be warned about; an expired token is kept and marked, answers 401 with a message that names the 90 days, and does not count towards the limit of 20 phones. The server side: `DELETE /device`, `expiresAt` and `expired` in the list of phones, `deviceIdleDays` in `GET /me` for a phone, the check in `deviceOrSession`. A refused call does not renew a token.

## 39. Demo mode: an account for each visitor

**Status:** built on 2026-12-21, with backend tests and a type check; not yet running on the public demo.

Decided on 2026-12-21: the public demo stops sharing one account. A visitor signs in with Google (the existing OIDC sign-in, [improvement 23](#23-sign-in-with-oidc)) and gets an account of their own, so what they upload is seen by nobody else; the daily reset still wipes everything. A shared login made every upload a publication to every other visitor, which is the main exposure of an open demo. `DEMO_MODE=true` does the following, and does nothing on other installations:

- **Sign-in settings fixed in code.** An account is made for anyone the provider admits, and a password opens only an administrator's account, whatever the database says. The reset restores the database from a dump, so settings kept there could silently come back.
- **No sharing, no app passwords.** Public links, sharing with everyone or with chosen users, and app passwords (which open WebDAV, and WebDAV takes files without the limits) answer 403, and the web client hides the buttons (`demo` in the answer to `/me`). `GET /users/directory` gives a visitor only their own login, as logins come from the visitors' email addresses and names.
- **Limits.** An account takes at most 100 files and 300 MB (the trash counts); an administrator is exempt. The check comes before each file, so uploads sent in parallel can take an account over it by the files in flight. The demo makes at most 60 accounts besides administrators and then turns newcomers away with the reason `demo_full` until the reset. The numbers are constants in `backend/internal/api/demo.go`.
- **A full disk** pauses uploads and sign-ups before the demo resets itself, which would wipe every visitor mid-use: see improvement 40. The operator sets `DISK_RESERVE` above the reset point.
- **Not decided here:** an anonymous "try it" button instead of Google. It would need bot protection of its own; Google's sign-in gives that and a verified identity for abuse reports.

The landing page text says what the demo keeps. The demo host switches over in a fixed order, so that the daily reset never meets a sign-in setting it does not know; that order is part of the operator's runbook, not of this repository.

**An account for app store reviews** (2026-12-23). A store asks for a login and a password to try a mobile app, and on the demo only an administrator has one; an administrator's account is not to be handed out. `DEMO_REVIEWER` names one ordinary account that signs in with a password and may make app passwords. It is set in the environment, so the reset does not undo it, and no sign-in through a provider is given that login. Chosen over a separate server for reviews.

## 40. Disk space: a reserve on every volume

**Status:** built; checked in backend tests and the backup script against a temporary database. Not yet checked on a NAS install or the public demo.

Decided on 2026-12-22: an install shows the free space of every volume it can measure, to administrators only, and keeps a reserve of 1 GB by default on each. Others get an error that suggests contacting the administrator. Below the reserve no new copies are made: no uploads, imports, previews, video copies or backups. A full cache volume does not refuse uploads, as the original is the thing to keep.

- **One gate**, `backend/internal/disk`: a volume with no figures, or with a report older than 10 minutes, never stops anything, so an install with an older compose file keeps working.
- **Volumes the application does not mount** (database, backups) are measured by the backup service and written to `volume_reports`. A read-only mount of an empty directory on the database's disk was chosen over mounting the database directory, which would give the service its files.
- **Waiting work** is snoozed for 5 minutes at a time, which uses up no attempts. An import keeps its place.
- **Known limit:** a piece of a resumable upload is measured only when it starts, so pieces sent at once can together go a little into the reserve.
- **The environment's floor** (`DISK_RESERVE`) exists for the demo, whose reset restores the settings from a dump.
