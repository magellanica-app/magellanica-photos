# Architecture

How the application is built and the decisions that shape it. The [diagrams](diagrams.md) show the containers, the path of a photo and what leaves the machine. Settings are in the [deployment guide](deployment.md) and plans in the [roadmap](roadmap.md).

## Decisions

### Stack

| Topic | Decision | Why |
|---|---|---|
| Backend | Go, a modular monolith in one binary with the frontend embedded | Low memory use, simple deployment |
| Frontend | Vue 3, Vuetify, Pinia, Vite, in the style of PatternFly 6. The timeline grid is custom | Vuetify has no virtual grid of this kind |
| Database | PostgreSQL with `pgvector` | Relations, JSONB for EXIF, and permissions and vector search in one query |
| Job queue | River, on PostgreSQL | A photo and its job are written in one transaction, with no Redis to run |
| API | REST described by OpenAPI, server-sent events for progress | Suits browsers, files and caching |
| HTTPS | The application serves it itself when `HTTPS_ADDR` is set, with its own self-signed certificate or a given one. The provided deployments turn this on, and a reverse proxy is optional. See [HTTPS from the application](deployment.md#https-from-the-application) | Phones pair over HTTPS only, and WebDAV sends a password with every request. A proxy is useful for a public domain |
| Pictures | libvips through govips, LibRaw for camera RAW, exiftool for metadata | Fast, with little memory; exiftool knows camera-specific tags |
| Video | ffmpeg built with only the parts the application uses | Debian's package adds about 360 MB |
| Interface language | Ten languages in typed TypeScript files; the API keeps its errors in English | The type check catches a missing translation |

### Library

| Topic | Decision | Why |
|---|---|---|
| Originals | Never modified. Uploads and imports are copied into the library, and the source folder is left untouched | The library is the one copy that matters |
| Library folders | Read in place and never copied, from a mount that is read-only unless the installation allows deleting. A file is identified by its path, so an edit keeps the photo with its albums and tags | A share that Lightroom works in would double in size, and Lightroom rewrites files on every rating |
| A library file that disappears | Two scans in a row must miss it before its photo goes to the trash. A folder that is absent, suddenly empty or partly unreadable stops the scan and marks nothing | An unmounted share looks the same as deleted files |
| Deleting files in library folders | Off unless an administrator turns it on for a folder. Only a permanent delete by the owner in the browser does it, only for the files the dialog listed, and only if they are as the last scan read them | The files are the owner's only originals, and another program works with them |
| Links in library folders | Symbolic links are never followed. Whoever can write to the share is trusted | A link could point at another user's files |
| Trash | No automatic expiry. Only the owner restores or permanently deletes | Nothing is lost by waiting |
| Permanently deleted photos | The hash stays. Scans, WebDAV and phones do not bring the photo back; an upload in the browser does, and so does a library folder's file that two scans in a row missed and that is back | Scanning a folder again must not undo a deletion |
| Versions | `photo_links` hides one file under another: a Live Photo's video, the original of an edited copy, or a RAW under its JPEG. Hidden files leave every list and follow the top photo into and out of the trash | One item in the timeline, with no file lost |
| Live Photos | Paired by Apple's `ContentIdentifier`, never by name or time | Names repeat, and would join unrelated files |
| Disk space | Every volume keeps a reserve, 1 GB by default, below which nothing new is written there | A full disk can stop the database |
| Backups | A nightly `pg_dump` by the `backup` container. Originals are left to folder snapshots, and previews can be made again | See [Backups](deployment.md#backups) |

### Sharing and privacy

| Topic | Decision | Why |
|---|---|---|
| Sharing | Photos and albums, with chosen users or with all. Recipients only view, unless an album lets them add their own photos | Ownership of an album and of each photo stays separate |
| Originals | Only the owner gets them, not even an administrator. Others get previews, and videos without metadata | Originals carry the place and the camera |
| Videos without metadata | The H.264 copy, or else a version repackaged without encoding on the first request and kept in a bounded cache | Takes seconds, loses no quality and needs no graphics |
| Tags, favorites, archive, people | Personal to each user | Other users' names and choices stay private |
| WebDAV | A virtual folder tree per user, whose files point to photos. Deleting there never deletes from the library. Only app passwords work | Sync apps delete on the server what was cleared from the phone, and a lost phone can be revoked alone |
| Paired phones | A device token reaches only its owner's own photos. It may upload, tag, favorite, fill albums and move photos to the trash, but not delete for good, share or change the account | What a stolen phone can do is limited and can be undone |
| Lightroom plugin | A token of its own kind reads the list of edits to the user's library folder photos and nothing else. The catalog keeps the number of the last edit it applied, not the server | The token lies on a computer for years, and a catalog restored from a backup must get the later edits again |
| Map | The browser loads tiles from OpenStreetMap, which sees the viewer's address and the area viewed | Self-hosted tiles take gigabytes |
| Place names | Looked up in a GeoNames copy in the database, so coordinates never leave the NAS | A public geocoder would receive the location of every photo |

### Video copies

An optional transcoder service makes H.264 copies of videos and motion that some browsers cannot play. It uses VAAPI for decoding, scaling and encoding on Intel or AMD graphics. Its image is separate for each maker of graphics, as each needs its own drivers. The application keeps the queue and sends paths over HTTP with a token; the service reads the library and writes the copy to the cache. By default a copy is made when someone first plays the video. Intel tone maps HDR with OpenCL. AMD tone maps the scaled frames on the CPU. The measurements are in the [benchmark](benchmark.md#video-results).

## Ingest and processing

Every source (browser, phone, WebDAV, folder scan, Google Takeout) goes through one path. Only library folders differ: their files are recorded where they are.

1. Stream the file to a temporary file on the same filesystem, computing its SHA-256.
2. Look for a duplicate by `UNIQUE (owner_id, sha256)`. Deduplication is per user.
3. Rename it atomically to `originals/{owner_id}/{sha[:2]}/{sha}.{ext}`.
4. Create the photo and its `process_photo` job in one transaction.
5. A worker reads the metadata and makes a grid and a viewer preview in WebP, upright and in sRGB. Until then the photo is in no timeline or album. A video gets its previews from a frame, and a motion photo has its video extracted.

Jobs resume after a restart. Processing has `WORKERS` workers (3 by default), and bulk imports run at low priority. Scans, video work and ML have queues of their own, so none holds up new photos.

An original with no database record is never removed: after restoring an older backup, those are the photos uploaded since.

## Reading files

Everything that decodes a picture or a video goes through `parse.Parser`, and a test fails on any call around it. With `MEDIA_SOCKET` set, as in the provided deployments, the work is done by replicas of the media service, which have no network and receive files as open descriptors.

- **One process per file.** A malicious file that takes over its process does not see the next file.
- **Warm processes** are an option for administrators, for faster imports: ExifTool and a JPEG renderer stay loaded and fork a restricted process for each file.
- **Without the service** the application reads files itself, with everything it has access to, and warns about it at every start.

See [Media service](deployment.md#media-service).

## Machine learning

An optional, stateless Python service turns viewer previews and search texts into vectors and finds faces. It has no access to the database: the application calls it over HTTP with a token, stores the results and checks permissions. It can run on any machine, and the library works without it.

- **Queue:** there is no job per photo. A periodic job takes the photos that have no vector for the configured model, so new photos, a first run and a change of model are all the same case.
- **Models:** vectors are stored with the model's name and never compared across models.
- **Search:** an exact scan over the photos the user can see, in one query with the permission check. An index is added only if this gets slow.
- **Similar photos:** a duplicate needs close vectors and a second sign, a matching preview hash or capture time. Nothing is removed without the owner's choice.
- **People:** faces are grouped per owner and private to them.

## Data model

The schema is in `backend/db/migrations`. The main tables:

| Area | Tables |
|---|---|
| Accounts | `users`, `sessions`, `user_identities`, `totp_recovery_codes`, `app_passwords` (WebDAV passwords, device and Lightroom tokens), `device_pairings` |
| Photos | `photos` (videos too, told apart by MIME type), `photo_links`, `photo_places` |
| Organization | `albums`, `album_photos`, `tags`, `photo_tags`, `photo_favorites`, `photo_archive` |
| Sharing | `photo_shares`, `album_shares`, `album_links` |
| Sources | `library_folders`, `photo_files`, `library_file_events`, `import_runs`, `import_files`, `takeout_entries`, `imported_metadata`, `photo_sidecars`, `photo_embedded`, `webdav_entries`, `webdav_albums` |
| Machine learning | `photo_embeddings`, `similar_pairs`, `people`, `photo_faces`, `face_scans` |

Settings that an administrator changes in the interface are columns of the single row of `system_settings`, and a user's own are columns of `users`; technical ones stay in the environment.

## Access control

Permissions are decided in SQL. A request for one photo or its files goes through `visiblePhoto`, which answers 404 rather than 403, so that a response does not reveal which photos exist. Lists repeat the same conditions in their own queries. A photo is visible to:

- its owner and administrators;
- everyone, if it or an album containing it is visible to all users;
- the users it, or an album containing it, is shared with. An album counts for a photo of someone other than its owner only while that user can see the album.

A photo in the trash is visible only to its owner, a permanently deleted one to nobody, and a version hidden under another photo only to its owner and administrators.

- **Administrators** see all users' photos and can move them to the trash, but cannot restore them, delete them for good or download originals.
- **Public links** open one album, with a random token, an optional expiry and an optional password with limited attempts. A visitor gets previews and videos without metadata, and no names, cameras or places.
- **Locations** are returned by the API only if an administrator turns that on, and then to everyone who can see the photo. Previews contain no EXIF.
- **Sessions** are HttpOnly `SameSite=Lax` cookies, and requests from other origins that change data are refused. There is no registration: a CLI command creates the first administrator. A sign-in provider may create accounts if an administrator allows it.
- **The database role** of the application is not a superuser. A migration that needs a new extension must add it to the init scripts and to `db-role-sql`.

Revoking access takes effect on the server at once, but a browser may still show previews from its cache.

## Repository layout

```
api/openapi.yaml   REST contract, the source of truth for both sides
backend/           Go module
  cmd/             the application, the transcoder and the image benchmark
  internal/        packages by area: api, ingest, jobs, parse, storage, webdav, ml, ...
  db/              goose migrations and sqlc queries
frontend/          Vue application, with a client generated from OpenAPI
ml/                ML service in Python
deploy/            Dockerfile and Compose files
docs/              guides
scripts/           release and benchmark scripts
site/              project website
```
