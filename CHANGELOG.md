# Changelog

Changes in each release. Add changes under "Unreleased" as they are made; `make release` turns that section into the version, and CI takes the release notes from it. See [Releases](docs/development.md#releases). A release that asks for manual steps begins with **Before you update**. How to update is in [the deployment guide](docs/deployment.md#updating).

## Unreleased

**Before you update:** dump the database: this version changes it.

- A phone can send with a file when it was taken (`takenAt`), and that date is used when the file has none of its own, such as a screenshot. An older server ignores it.
- Tags and descriptions are read from the `.xmp` files next to photos in library folders and folder imports, and the date and the place when the photo's file has none, see "XMP files" in the deployment guide. The first scan of each library folder after the update adds them to the photos already there. A description that later changes in the file replaces the one in the application.
- Keywords and descriptions inside the photos' own files, where Lightroom writes them for JPEG, DNG and TIFF, are read too, see "Keywords inside the photo's file" in the deployment guide. Photos already in the library get them when their file changes or their previews are made again.
- A photo in a library folder keeps the turn made in the application and its faces with their names when another program changes only the metadata in its file. Until now every change of the file dropped both.
- A new command, `magellanica-photos export`, copies the photos into a folder under their own names, by album, with tags and descriptions in XMP files, see "Exporting the library" in the deployment guide.
- Deleting a photo permanently in the browser can delete its files in a library folder, such as one Lightroom works in. It is off until you mount the folders writable and turn it on for a folder, see "Deleting files" in the deployment guide. The dialog lists every file first.
- The timeline can be filtered by library folder and subfolder, next to camera and lens.
- A photo can be added to an album from the viewer, in its "⋮" menu. The dialog marks the albums the photo is in already. The details beside the photo list its albums: open one, add the photo to another or take it out.
- When the RAW of a RAW + JPEG pair is deleted from a library folder and the JPEG is kept, the photo no longer shows a RAW that cannot be opened, and the folder does not count it as missing. When the JPEG is deleted and the RAW is kept, only the JPEG goes to the trash, and the RAW takes its place with its albums, tags and description.
- Fields, menus and outlined buttons have the same light border.
- A library folder can be removed with its photos still in it: they leave the application and the files stay.
- A photo deleted permanently whose file also went from its library folder comes back as a new photo when the file does. Until now it stayed hidden.
- **Files** of a library folder shows its history: what the scans found with each file and when, for any period, until it is cleared. Before, it listed only the files with a problem.
- Files of a library folder that were "still being copied" during a scan are read a minute or two later, not after the folder's interval, and a file whose modification time lies in the future no longer waits until then.
- A plugin for Lightroom Classic brings the tags and descriptions changed in the application into its catalog when Lightroom starts, and marks there the photos deleted for good, see "Lightroom Classic" in the deployment guide. Changes are recorded from this version on; **Write existing tags** in the profile adds the earlier ones.
- A RAW that the application cannot decode is put under its JPEG like any other. Until now it stayed next to it as a photo of its own without a preview. The viewer says that such a RAW cannot be shown and offers its original. Press **Retry failed photos** on the administration page once to pair those already in the library.

## 0.9.0 - 2026-12-29

**Before you update:** dump the database: this version changes it.

- The ML service is published as a container image, `magellanica-photos-ml`, and can run next to the application, see "Search and people" in the deployment guide.
- The application sends the ML service 8 photos at a time, not 16, so that a slow processor answers in time.
- A text search no longer waits for the whole batch of photos the ML service is embedding on the CPU.
- The ML service can run its model with OpenVINO on an Intel processor or its graphics, set by `ML_OPENVINO`.
- The ML service starts from its cached models without asking Hugging Face, which could hold a start up for a minute when it limited requests.
- The ML service loads a fixed revision of its search model, and the administration page shows it and the face model. With OpenVINO the first start of this version converts the model again.
- Published images carry a signed attestation of their build, see "Checking an image" in the deployment guide.
- The activity journal now also records who changed access or deleted something: users and passwords, sessions and phones, sharing and public links, deletions for good, library folders, imports and settings.
- The activity journal is always on: `ACTIVITY_LOG` is gone, and web sign-ins and uploads are recorded on every installation.
- The images carry the license texts of the software they are built from, see `NOTICE.md`.
- An uploaded original is now written through to the disk together with its folder, so a power cut right after an upload is less likely to lose it.
- The security settings list the browsers signed in to your account, and each can be signed out. The browser and system are noted, not the address.
- What a disabled user has shared, their albums included, no longer shows to other people in lists, search or albums. Albums that others own keep what was added to them. Their library folders are not scanned.
- On the users page an administrator can delete for good all photos of a disabled user.
- `MAX_MEGAPIXELS` applies to videos before a frame of them is decoded.
- Demo mode does not take files in pieces, whatever `RESUMABLE_UPLOADS` says.
- `make ml` without `ML_TOKEN` listens to its own machine only. If the server calls it over the network, set the same `ML_TOKEN` for both. The application warns at start when the service is on another machine and no token is set.
- Keep a copy of `TOTP_KEY` apart from the database dumps, not with them, as the guide now says.
- The application's container has a healthcheck, shown by `docker compose ps`. It needs the new Compose file or TrueNAS YAML.
- The administration page warns when the media service is not connected, and the service logs a warning when it cannot reach the application.
- The application, the media service and the transcoder write their version to the log at start.
- The application refuses to start on a database that a newer version has used. This protects from going back to this release or a later one; 0.8.3 and older do not check.
- A permanent deletion that cannot remove one of an item's files, such as of a RAW and JPEG pair, keeps them all.
- The deployment guide has a "Troubleshooting" section.
- The transcoder for AMD graphics makes copies of HDR videos, tone mapped to SDR on the CPU. Take the new `latest-amd` image. Copies that failed before stay failed until you reset them, as in "Video copies" in the deployment guide.

## 0.8.3 - 2026-12-27

- When the session ends during an upload, a notice says how many files were not sent, and after signing in again on the same page they are listed, ready to be retried. Signing in through a provider reloads the page, and the list is lost.

## 0.8.2 - 2026-12-27

**Before you update:** without `IMAGE_TAG`, the Compose file and the TrueNAS YAML now name a release instead of `latest`. If you run `latest` and want to stay on it, set `IMAGE_TAG=latest` in `.env`, or keep `latest` in your YAML: going back to an older build is not supported.

- The pairing screen says what a paired phone can do, including moving photos to the trash, and the share dialog says that administrators see all photos.
- A wrong password of a public link or a wrong two-factor code shows an error instead of the sign-in page.

## 0.8.1 - 2026-12-26

**Before you update:** dump the database: this version changes it, and you cannot go back to an older version without that dump. Check that the disk of the library is mounted, as the server now refuses to start when it finds none of the originals. **Take the new Compose file** (on TrueNAS, the new `backup` service from the YAML in the deployment guide): a new image alone does not change the backup service. Then close the dumps made before with `sudo chmod 600 data/backups/*.dump`, and `.env` with `chmod 600 .env`. If you run the transcoder, add the `networks` lines to it, as in "Video copies" in the guide.

- Fixes for CVE-2026-150694 and CVE-2026-150718 in LibRaw, which reads camera RAW files, and builds with Go 1.27.5 and `golang.org/x/net` 0.64.0. The deployment guide now puts the transcoder on a network with no way out: add the `networks` lines to one you already run.
- New database dumps and the `.env` of the quick start are readable by their owner only. The dumps need the new Compose file. On an installation that exists, run `chmod 600 .env` and `sudo chmod 600 data/backups/*.dump`.
- Changing a password can also disconnect paired phones and WebDAV apps. It is on by default when an administrator resets a password.
- `POSTGRES_SHARED_BUFFERS` in `.env` sets the memory of PostgreSQL, `1GB` by default. It needs the new Compose file.
- Albums, tags and other lists show an error with Retry when the server cannot be reached or fails, instead of looking empty.
- The administration page shows the last database dump and warns when it is old. The backup service checks each new dump, tries a failed one again, makes up for a missed night and refuses a `BACKUP_KEEP` below 1. **Take the `backup` service from the new Compose file:** a new image alone does not change it.
- Failed photos can be processed again: a button in the queue on the administration page, and `render-previews`. Photos left in processing after crashes are queued again or shown as failed.
- A new command, `magellanica-photos verify-originals`, reads every stored original and marks the damaged ones; uploading or importing such a file again replaces it.
- **The server refuses to start when the database lists photos and none of their files is in the library folder**, as when its disk is not mounted. It keeps a marker file, `originals/.magellanica-library`, there; see "Restoring" in the deployment guide.
- A photo whose original is missing or truncated is no longer reported as already in the library: uploading or importing the file again, or a library folder scan that reads it, restores it. A scan of an import folder can still skip unsupported files, so keep a separate copy of the source.
- A file deleted from a library folder can be uploaded again from a phone; its photo is then kept in the library and stays in the trash until the file returns to the folder. While no scan has found the file away, uploads are asked to try again.
- A library folder scan restores a lost original from a file it had recorded as a duplicate, and uploads are no longer refused for good after a folder file is overwritten with something else.
- The details of a folder or Google Takeout import list the paths of unsupported files. Imports finished before this version show only their number.
- MP4 videos branded XAVC, 3GP videos and old MOV files without a file type header are imported. Library folders read files skipped before again at their next scan. AVI, MKV and MTS (AVCHD) videos and Sorenson and Cinepak codecs are imported too; most browsers cannot play them, so they show a still image and can be downloaded.
- Uploads in the browser belong to the account that started them: they stop when the account changes, and logging out during an upload asks first.
- On a new installation, `create-admin` run while the server is starting no longer fails on the database migrations.

## 0.8.0 - 2026-12-25

**Before you update:** if you take the new Compose file, first make the `TLS_DIR` folder and follow "Moving from Caddy" in the deployment guide. An install with its own Compose file or TrueNAS YAML needs the new `backup` service to show the space for the database and backups.

- **The Compose files no longer run Caddy: the application serves HTTPS itself**, on the same port, with a certificate it makes once or one of yours. An existing installation that takes the new Compose file needs a `TLS_DIR` folder first, and browsers and sync apps have to accept the new certificate; see "Moving from Caddy" in the deployment guide. Updating only the image changes nothing.
- The application compresses its pages and API answers with gzip, over HTTP and HTTPS, so they load faster without a proxy.
- The quick start in the README sets every variable the Compose file requires.
- A new photo viewer. Back and the date are top left; the heart, share, download, trash, the details and a "⋮" menu (rotate, similar, album cover, archive, full screen) top right, and on a phone the main actions are a labelled bar under the photo. The description, date, place, camera, tags and file are in a panel beside the photo, which each browser remembers. The shooting settings are one line at the bottom left; versions of a photo are a switch.
- Favorites are marked with a heart instead of a star, as in the phone apps. In the viewer it no longer blinks when you step through photos.
- Selecting photos no longer shifts them: the selection bar takes the place and the height of the filter row or the page title. When its buttons do not fit, they are now in a menu at any screen width, not only on a phone.
- Fixed: after the database was emptied or restored from an earlier dump, as on a resetting demo, a browser could show the previews of earlier photos in place of new ones.
- Reloading a page no longer shows its content sliding out from under the navigation.
- The timeline can be shown as a list: a row per photo with its name, date taken, camera, lens, exposure, dimensions, size and place, or a few lines of these on a phone. The toggle is in the timeline toolbar; each browser remembers the choice, and the grid stays the default.
- The viewer names the place where a photo was taken, such as a city and its district, in place of the coordinates. An administrator loads the GeoNames data once, under Administration or with `magellanica-photos load-places`; until then nothing changes. See "Place names" in the deployment guide.
- A paired phone can tag its owner's photos, add them to the owner's albums or take them out, and move them to the trash, which keeps them until the owner deletes them for good. Restoring, deleting for good, sharing and the account stay with the browser.
- `DEMO_REVIEWER` names one account of the demo that signs in with a password and may make app passwords, for an app store review.
- A reserve of free disk space, 1 GB by default, changed in **Administration → Disk space**, which shows the free space of every volume. Below it uploads and imports are refused, previews and video copies wait, and the nightly dump is put off until there is room. `DISK_RESERVE` sets a floor the setting cannot go below. An install with its own compose file or TrueNAS YAML needs the new `backup` service from the deployment guide, or the database and backup volumes show no figures.
- Fixed sign-in through a provider (such as Google) in the container image: the image had no CA certificates, so the application could not reach the provider and answered "The provider cannot be reached".
- A demo mode (`DEMO_MODE=true`) for a public demo: every visitor signs in through a provider and gets an account of their own with at most 100 files and 300 MB, and sharing, public links and app passwords are off. See `docs/deployment.md`.

## 0.7.0 - 2026-12-19

**Before you update:** replace any password or token that still holds `change-me`, the database role's in the database too ("Database role" in the deployment guide), or the application does not start.

- Profile and Administration now show one section at a time, with searchable settings and a section menu on phones. Administrators can save or cancel changes at the bottom of the screen and are prompted before leaving an edited section.
- The Map page no longer asks OpenStreetMap for tiles when an administrator has hidden locations or the library has no located photos, and says under its title that OpenStreetMap sees the visitor's IP address and the area viewed, never which photos are there.
- A paired phone that does not call the server for 90 days stops working; it stays in Profile → Phones, marked as expired, until it is disconnected, and an expired phone does not count towards the limit of 20. A phone that backs up is not affected. WebDAV app passwords do not expire.
- A paired phone can take itself off the server with `DELETE /api/v1/device`, which the apps will use when the server is removed from them. The list of phones has `expiresAt` and `expired`, and `GET /me` tells a phone `deviceIdleDays`.
- The application does not start while the password in `DATABASE_URL`, or `MEDIA_TOKEN`, `TRANSCODER_TOKEN` or `ML_TOKEN`, is still an example of the guide (it holds `change-me`). The guide now writes its examples as `<change-me-app>`, and `.env.example` leaves the three secrets empty, so that compose asks for them. On an existing installation change the database role's password too: see "Database role" in the deployment guide.
- The application warns at start when `ML_URL` or `TRANSCODER_URL` is an `http` address of another machine, over which a token and photo previews travel unencrypted.
- WebDAV requests are logged without their path, login and the client's agent, and ones that succeed quickly only at `debug` level.
- When the server does not answer, or fails, the web interface keeps the user signed in and offers to try again, instead of showing the login page. A sign-out the server did not confirm is reported.
- The application can serve HTTPS itself, next to HTTP: `HTTPS_ADDR` turns it on, with a certificate from `TLS_CERT_FILE` and `TLS_KEY_FILE`, or one it makes once and keeps in `TLS_DIR`.
- A phone is paired over HTTPS only: the QR code no longer holds `http` addresses, so open the web interface over HTTPS, or set `PUBLIC_URL` to an `https` address. When the application serves the certificate itself, the code carries its fingerprint.
- By date added the timeline has a title for each month the photos were added in.
- With the interface in English, a browser that prefers another language gets dates with the day first rather than American ones.
- The timeline's toolbar is one row: tags, types, cameras, lenses and dates are in a panel behind a "Filters" button, with shortcuts for this and last year, and the order is a menu. A range of dates shows as one chip.
- A paired phone can search by description, see its owner's people and their photos, and mark favorites.
- A paired phone can send a large file in pieces with the [tus protocol](https://tus.io) and go on after a broken connection. Unfinished uploads are kept in `library/tmp/uploads` for 14 days after their last piece. `RESUMABLE_UPLOADS=false` turns it off.
## 0.6.0 - 2026-12-07

**Before you update:** with a Compose file, follow "Moving an existing installation" in the deployment guide, and add `MEDIA_TOKEN` to `.env` when you take the new file.

- The viewer shows a photo or video in full screen, by a button or the F key.
- A field with several chosen values, such as the filters or the people to share with, has a button that clears them all.
- Sharing an album: everyone who sees it can be allowed to add photos, or chosen people in one field instead of a switch for each. The album's owner can now remove anyone's photo from the album, which stays in its owner's library. One migration runs on the first start. The note in the dialog no longer says that recipients can download originals, which only their owner can.
- The timeline finds photos by a part of their file name, and lists them by date added as well as by capture date. By date added it is one list, without months. One migration adds two indexes.
- TIFF and Phase One IIQ photos are accepted. A TIFF is told by its `.tif` or `.tiff` name; of one with several pages the first is shown. An IIQ carries only a tiny preview of its own, so its previews are decoded from the sensor, which for the largest backs may take more memory than the application allows. Files already in library folders come in at the next scan.
- The H.264 copy of a video shot upside down or sideways, such as a Live Photo from an iPad's front camera or a portrait video, kept its rotation: the transcoder's ffmpeg dropped it and the copy played turned. The transcoder now puts the original's rotation back without encoding the copy again. A copy made before the update stays as it was until it is made again.
- Warm processes in the media service, off by default and turned on by an administrator on the administration page, without a restart: each replica then keeps ExifTool and a JPEG renderer loaded and forks a restricted process for each file. On an Intel N150, 3551 JPEG took 30 minutes instead of the 44 of the media service without them, and each waiting replica takes about 55 MiB more. The compose files also limit each replica to 512 processes. See "Warm processes" in docs/deployment.md.
- The media service can be turned off on a machine too small for it, at the cost of its protection: `MEDIA_SOCKET=` and `MEDIA_REPLICAS=0` in `.env`. The application then reads pictures and videos itself and warns about it when it starts. See "Small machines" in docs/deployment.md.
- Pictures and videos are read by a service of its own, `media`, from the same image: no network, no database, no secrets and no library, one open file at a time in a process that ends with it. The compose files and the TrueNAS YAML run four replicas with 1.5 GB each and give the application 1 GB. A new compose file needs `MEDIA_TOKEN`; an installation keeps working as it was until its compose file changes. Processing takes longer, as every file starts a process: on an Intel N150, 3551 JPEG took 44 minutes instead of 30. See "Media service" in docs/deployment.md.
- A download of a video without its metadata that is not taken for two minutes ends, rather than keeping ffmpeg waiting.
- libvips no longer offers the loaders its authors do not trust with files from anyone, such as ImageMagick's and those of PDF, SVG or JPEG XL, none of which reads a format the application accepts.
- The published image installs its Debian packages afresh with every build, so Debian's fixes arrive with the next one rather than with the next base image. An update downloads about 60 MB more.
- Pictures over `MAX_MEGAPIXELS`, a new setting of 250 by default, are no longer processed: the upload is kept and marked as failed, with the size in the reason. A larger picture already in the library fails when its previews are made again. The machine learning service takes JPEG, WebP and PNG pictures up to 20 megapixels and files up to 16 MiB, which covers the previews the application sends it.
- An upload that stops, or brings less than 16 KiB in a minute of waiting, is ended with an answer of 408, and idle connections close after 3 minutes. Slow uploads that keep coming are not limited.
- The map's background worker is part of the build. Its address answered with the page of the application, and the browser's console said "Worker failed to load".
- Every answer carries security headers, however the application is installed: a Content-Security-Policy that lets a page run and load only what the application serves, and the map's tiles from OpenStreetMap; `X-Content-Type-Options: nosniff`; `X-Frame-Options: DENY`, so another site cannot frame the application; and `Referrer-Policy: strict-origin-when-cross-origin`. A proxy or CDN that adds scripts of its own to the pages, such as Cloudflare's Rocket Loader or Web Analytics, will find them blocked.
- The sign-in page and the account menu show what the running image was built from, beside the link to the source code: the last release, the commits since it and the commit, such as `v0.5.0-35-ge6f0348`.
- **Before updating an existing installation with a compose file, follow "Moving an existing installation" in the deployment guide:** the compose files now sign the application in to PostgreSQL as `magellanica`, a role without SUPERUSER, with a password of its own in the new `APP_DB_PASSWORD`, and do not start without it. A TrueNAS app keeps working with its old YAML until you move it the same way. New installations get the role by themselves.
- Wrong passwords of a login slow down the address they come from, not everyone: 5 from one address, and 50 for the login from all addresses together. Where a proxy gives the address, one that tries many logins waits after 100. Behind a proxy or tunnel, name the header with the visitor's address in the new `CLIENT_IP_HEADER`, such as `CF-Connecting-IP`, or all visitors still count as one. See "Wrong passwords" in the deployment guide.
- The compose files and the TrueNAS YAML run the containers with fewer rights: no gaining of privileges, and for the application a read-only file system and no capabilities. Large temporary files of image processing go into `tmp` under the cache. An existing install changes only when its YAML is updated, as in "Container rights" of the deployment guide.
- Requests that change data and that a browser sends from another site, another port of the same address or a sibling subdomain are refused, and a JSON request body must be sent as `application/json`. Where browsers reach the application over plain HTTP through a reverse proxy of your own, it must pass the `Host` header on. A script of your own that posts JSON has to set `Content-Type: application/json`.
- Videos without their metadata: public links no longer play the original of a video, whose file holds the place it was shot and the phone. They play its H.264 copy or a version repackaged without that metadata, made the first time the video is played, at the quality of the original. Only the owner of a photo or a video downloads its original now, administrators included; others download a photo's preview or a video without metadata, and play videos that way. The viewer's download button offers the owner the original or the file without metadata. The application's own ffmpeg makes the version, so it needs no transcoder. These versions are kept in the cache within `CLEAN_CACHE_MAX` (20G by default), the longest unplayed making room, and leave `CLEAN_MIN_FREE` (1G) free on its disk. One migration runs forward only on the first start.
- Albums others can add to: in the sharing of an album its owner chooses who of the recipients may add their own photos, from the browser, over WebDAV or from an API client. Each removes only their own photos, and the owner may make one of another user's the cover. Those photos are seen by everyone who sees the album, its public links included, and leave it while their owner has no access to it. Such an album says at its top that it is shared and whether it has a public link. One migration runs forward only on the first start.
- People: each user chooses in the profile where faces are found, everywhere (the default) or only in the albums they pick, so that, say, sports events stay out of People. Faces already found elsewhere are hidden, not deleted, and come back with their names. One migration runs forward only on the first start.
- The "Shared with me" page is gone. The albums page has a "Mine / All" switch, saved for the user, that shows the albums shared with you next to your own, with their owner, and the timeline marks other users' photos as shared. One migration runs forward only on the first start.
- People: each person has an address of their own, with "People / Name" at the top in place of a button back, so the browser's Back and a reload keep the person.
- The profile and the administration page have a list of their sections on the right, which jumps to a section and follows the scrolling. On a phone and other narrow pages a "Sections" button that stays at the top opens it. The address keeps the section, so a reload returns to it.
- The queue names every kind of background job in the interface language; nine showed as identifiers. "Machine learning" is now "Indexing for search", and scans of imports and of library folders are told apart.
- People look like the rest of the application: the list shows cards like albums, with the number of photos, and a person's page shows their photos in the same grid as an album, archived ones included. Select photos to move them to another person or to mark them as not this person; renaming and merging are in the menu next to the name.
- Phones: Safari on an iPhone no longer stays zoomed in, with the page cut off at the sides, after typing in a field, as fields use 16px text on touch screens. On narrow screens the app bar shows the logo alone instead of a cut off name. On a phone the explanation under a page title waits behind an "i" button beside it, and the map gets smaller under a list of photos, so that a photo shows whole. Also on a phone: lower "Around this day" cards, a lone photo of a year in Memories fills the width, map markers are smaller, and the tables of the administration and log pages show each row as a list of values.
- The license changes from MIT to [AGPL-3.0-only](LICENSE). Releases up to 0.5.0 stay under MIT. The sign-in page, public album pages and the account menu link to the source code.
- Connect a phone: the profile has a Phones section with a QR code and a one-time code that pair an API client with the account. The client gets a device token, listed in the profile and revoked there. A token can upload photos (`PUT /api/v1/device/files`, the file as the body), ask whether files are already in the library (`POST /api/v1/photos/check`), and list or create albums, and read the library (the lists, photos and previews the account can see, and the originals of its own photos), but cannot change or delete photos or change the account. One migration runs forward only on the first start.

### Fixed

- ffmpeg in the images moves from 7.1.5 to 8.1.4, as fixes for known vulnerabilities are documented for the 8.1 branch and not for 7.1. ffmpeg and ffprobe now share their libraries, so the image is about 1 MB smaller to download all the same. The transcoder's images take it with their next build.
- Builds need at least Go 1.27.4, and golang.org/x/image 0.45.0, golang.org/x/net 0.62.0 and go-jose 4.1.6 replace versions with known vulnerabilities.
- Image builds no longer fail since Debian replaced the LibRaw source they fetched: it now comes from snapshot.debian.org.

- After a fast scroll through the photos, those on the screen appear without waiting for all the rows passed by: thumbnails are not asked for while the list flies past, one still on its way is dropped when its row leaves, and those on the screen are asked for first.
- The People page loads people as you scroll, 100 at a time, instead of all of them at once, and a person's page loads the full list only for a merge or a move.
- On a phone, tables keep showing each row as a block after the theme is changed; they turned back into wide tables until the page was opened again.

## 0.5.0 - 2026-11-29

**Before you update:** if you use the ML service, update it together with the application.

- Compare photos: a full-screen window shows two or three photos side by side, with a slider that wipes one over the other, or blinking between two. Zoom and position are shared, and the original is loaded for JPEG, PNG and WebP once you zoom in. It opens from the Similar photos page, where each group has a Compare button and the window can choose the photo to keep, and from the selection bar on any photo page when two or three photos are selected. It changes nothing by itself.
- A Spectrum theme, chosen in the appearance menu next to Standard: its own colorful backdrop with cyan controls and an amber Upload button, lightly darkened under the top bar, navigation and the page panel, so the wallpaper stays visible. It is kept per device and does not change the Standard color scheme and contrast. With the system's higher contrast setting its surfaces become opaque.
- Rotate a photo: the owner turns it left or right in the viewer. The original is not changed and downloads as it is; the previews turn at once, with a RAW or the original of an edited copy hidden under the photo. Search, similar photos and People follow: the photo gets a new search vector and hash, and its faces are scanned again, keeping groups you named or placed by hand. A turned photo zooms into its preview, and its Live Photo motion plays as filmed. A library file edited in another program shows the way it was saved again. Videos cannot be rotated yet, nor several photos at once. One migration runs forward only on the first start.
- People groups one person far more often: a new face is compared with the three nearest faces of each group instead of the oldest one, and a group that already holds a face of the same photo is skipped. On a labelled test library the old rule joined 30 of 134 pairs of the same person and the new one joins 110; the library held few different people, so the limit is provisional. Faces found only by the contrast retry for faded photos, which also finds faces in flowers and leaves, join groups only from a confidence set under People on the administration page (0.75 by default); changing it regroups the faces. Moves, merges and ignored faces are kept by later regroupings.
- On upgrade, photos whose faces were all grouped automatically are scanned again by the ML service so that their faces get a confidence and the new grouping; photos with an ignored face or a face in a named group keep their faces. Moves and merges made before the upgrade cannot be told from automatic groups: name a group to keep it. Update the ML service together with the application: People pause until the service reports face scores.
- The application holds less memory after heavy image work, such as hashing the previews of a whole library: the image limits glibc to two memory arenas (`MALLOC_ARENA_MAX=2`). On the NAS the process held 680 MiB without it and 120 MiB with it. `docker stats` also counts cached files; [Deployment](docs/deployment.md) shows how to see the process's own memory.
- Background search indexing and face scans are queued only when the ML service reports the corresponding model is available. An offline or unconfigured service no longer adds empty runs to the queue. Runs interrupted by an outage before processing any photo are excluded from completed-job counts.
- A service outage during face scanning leaves the photo queued for the next run. The ML log shows face recognition availability and can look up a photo's scan result by ID.

- A private People page groups faces in the owner’s photos. Owners can name or merge groups, move a face and ignore an incorrect detection. Background indexing resumes when the ML host is available. The optional self-hosted ML service can detect faces and return face vectors with YuNet and SFace. It is turned on with `ML_FACES=1` and an ML token on the service, which then downloads the models and checks their hashes, and with `ML_URL` and `ML_TOKEN` on the application, now in both Compose files and `.env.example`. See [Search and people](docs/deployment.md#search-and-people).

- Similar photos: a page that lists copies, edited versions and nearly identical frames (Duplicates), and other shots of the same scene (Similar shots), found from the vectors of the ML service and a hash of each preview. For a group you keep one photo and the others go to the trash with their albums, tags, favorites and shares moved to the one you keep, or you mark the group as not the same. Nothing changes without your choice, and a pair you marked is not offered again. Photos are looked at in the background after the ML service has made their vectors, and the previews of the photos already in the library are hashed in the first run. See [Similar photos](docs/architecture.md).
- Fixes found while checking sign-in with Google: the administration page no longer fails to draw once account creation through a provider is on, and unlinking a provider that is the only way in now says so near the button.
- Library folders: an administrator adds a folder of a new read-only mount, `FOLDERS_DIR` (`/data/folders`), with an owner and a scan interval, and its photos are read where they are, without a copy in the library. Scans run on a schedule and read only the folders and the files that changed. A file edited in another program, such as Lightroom, stays the same photo with its albums, tags and shares, and its previews are made again; a moved file follows its photo; a file that stays away for two scans sends its photo to the trash, where it shows that the file is not available, and the photo comes back with the file. Files that are not photos, that could not be read or that hold another photo's content are listed on the page. Links in the share are never followed. See [Library folders](docs/deployment.md#library-folders).
- To use it on an existing installation, add the mount to the application and to the transcoder: `${FOLDERS_DIR:-./data/folders}:/data/folders:ro` in a Compose file, or a dataset mounted at `/data/folders` on TrueNAS, and read [Library folders](docs/deployment.md#library-folders) for the permissions. Nothing changes without it. Until the transcoder is rebuilt and says it reads the folders, videos of library folders get no H.264 copy, and none fails. Three migrations run forward only on the first start.

## 0.4.1 - 2026-11-24

- Six tints for the Glass background (Fuchsia, Orchid, Raspberry, Twilight, Rose, Plum), chosen in the appearance menu once Glass is on and kept per device. Tables no longer draw a solid sheet over the glass panel.

## 0.4.0 - 2026-11-24

- An optional activity journal for the public demo: with `ACTIVITY_LOG=true`, web sign-ins and uploads are recorded in the `activity` schema of PostgreSQL, with the outcome, the browser and system family and a random session ID, and without IP addresses or credentials. Administrators read it on a new Activity journal page. It is off by default. See [Demo activity journal](docs/development.md#demo-activity-journal).

## 0.3.0 - 2026-11-22

**Before you update:** stop the old installation with `docker compose down`, using the old Compose file. The new file has another project name, so the old containers would otherwise keep running, with a second PostgreSQL on the same database folder.

- The project is renamed from Fuchsia Photos to Magellanica Photos. The command is now `magellanica-photos`, the images are `ghcr.io/magellanica-app/magellanica-photos` and `magellanica-photos-transcoder` (the old images stay but are no longer updated), and the session cookie is `magellanica_session`, so everyone signs in once more. To move an existing installation, change the `image:` lines of your Compose file or TrueNAS app and use `magellanica-photos` in `docker compose exec`; the data and settings are unchanged. Old GitHub links redirect to the new repository.

## 0.2.0 - 2026-11-22

- A Map page with the photos that have a location, in clusters that zoom in and open their photos, drawn with MapLibre GL JS on OpenStreetMap tiles loaded by the browser. The viewer's coordinates link to it. It follows the administrator's setting that hides locations.
- Memories: a strip of "N years ago" cards above the timeline and a Memories page with the photos taken on this day in earlier years, or on the closest day within three days.

## 0.1.1 - 2026-11-22

- RAW previews tolerate warnings in the camera JPEG, use LibRaw 0.22.3 for sensor decoding and reduce memory use on very large mosaic sensors.
- Very large RAW files no longer go over the default 4 GB memory limit: sensors above 120 MP are decoded at half size, and larger files fall back to the camera's embedded JPEG. This lifts the first known limitation of 0.1.0. All 20 difficult RAW samples of the [NAS comparison](https://github.com/magellanica-app/magellanica-photos/blob/v0.8.0/docs/benchmark.md#difficult-raw-files-with-default-viewer-settings) got a preview on the NAS, with the application and PostgreSQL together at a peak of 1.4 GB.

## 0.1.0 - 2026-11-21

The first release.

- Upload from the browser, with previews made in the background and progress shown as it goes
- Upload from phones over WebDAV, with app passwords and folders linked to albums. Checked with PhotoSync and FolderSync
- Import from a folder on the NAS, run by the administrator, which leaves the folder untouched and skips photos already imported or permanently deleted
- Import from Google Takeout, reading `.zip` and `.tgz` parts or an unpacked export: the dates and places Google kept, albums, descriptions, favorites, the archive and the trash. An edited copy is shown over its original, which the owner can switch to in the viewer. Several exports, and the same export imported again, give one library
- A timeline loaded month by month, with a year scrubber and filters by date, tag, camera and lens, and a "Mine / All" switch for the photos shared with the user
- A viewer with zoom and pinch, camera details and the location, and the original on zoom when the user chooses it
- Albums with covers, personal tags, bulk actions and a trash
- Favorites and an archive, each user's own, and descriptions in the viewer, which the owner edits
- Sharing of photos and albums with all users or by login, read-only for the recipient, and a "Shared with me" section
- Users managed by the administrator, with administrator and user roles and an administration page with all photos, preview settings and the job queue
- Search by description and similar photos, with an optional ML service on SigLIP 2
- Nightly database dumps with a tested restore, request logs in text or JSON
- The interface in ten languages (English, Russian, Simplified Chinese, Spanish, Brazilian Portuguese, German, French, Japanese, Korean and Italian), light, dark and high contrast themes and a glass mode
- JPEG, PNG, WebP and HEIC photos, and MP4 and MOV videos up to 4 GiB, which play in the viewer, with a download when the browser cannot play the codec
- RAW photos from cameras and phones, with browser previews, original downloads and a viewer switch between matched JPEG and RAW files. A RAW badge marks them and RAW + JPEG pairs in the grid, and the type filter finds them
- The motion of Google and Samsung motion photos, played in the viewer by a button, including for photos uploaded before
- iPhone Live Photos as one item: the video, uploaded before or after its photo, plays as the photo's motion and leaves the lists
- H.264 copies of HEVC, VP9 and AV1 videos, of HDR H.264 videos and of the motion of photos, made on Intel graphics by a transcoder service so that every browser plays them, at 1080p with HDR tone mapped, when the video is first played or after upload, as the administrator chooses
- Images for `linux/amd64` and `linux/arm64`, and `amd64` images of the transcoder, `fuchsia-photos-transcoder:latest-intel` with VAAPI and OpenCL, and `latest-amd` with Mesa's driver for SDR videos, built by hand

### Known limitations

- Very large RAW files that need a full decode can exceed the container's default 4 GB memory limit and trigger repeated restarts as the processing job retries. Try importing a small sample from your camera first. See [RAW photos](https://github.com/denuser/fuchsia-photos/blob/master/docs/deployment.md#raw-photos). Fixed in 0.1.1.
- Folder imports copy originals into the managed library. Lightroom XMP develop settings are not applied to previews.
