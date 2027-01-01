<p align="center"><img src="docs/images/banner.png" alt="Magellanica Photos: a self-hosted photo library for a home NAS" width="100%"></p>

A self-hosted photo library for a home NAS. Formerly Fuchsia Photos. Photos come in from the browser, from phones over WebDAV or from a folder on the NAS, and are organized into albums and tags and shared between the people who use the server.

It is built for modest hardware. It is developed and measured on an Intel N150 with 4 cores and 16 GB of memory, and the application is one Go binary next to PostgreSQL, with no Redis or other services. The quick start runs it as seven containers: the application, four replicas of the [media service](docs/deployment.md#media-service) that reads files in isolation, PostgreSQL and the nightly backup. Search by description is optional and can run on another machine.

**Status:** in active development. See [releases](https://github.com/magellanica-app/magellanica-photos/releases) and the [roadmap](docs/roadmap.md).

Magellanica Photos is built by two people with the help of AI coding assistants.

<img src="docs/images/tour.gif" alt="A tour of Magellanica Photos: the timeline, the viewer, search by description and albums" width="100%">

<table>
  <tr>
    <td width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/screenshots/timeline-dark.jpg"><img src="docs/images/screenshots/timeline-light.jpg" alt="The timeline, with photos grouped by month and filters by tag, type, camera, lens and date"></picture></td>
    <td width="50%"><img src="docs/images/screenshots/viewer.jpg" alt="The viewer with the camera, exposure and place of a photo"></td>
  </tr>
  <tr>
    <td>The timeline, by month, with filters</td>
    <td>The viewer, with the camera and the place</td>
  </tr>
  <tr>
    <td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/screenshots/search-dark.jpg"><img src="docs/images/screenshots/search-light.jpg" alt="Search by description: dog on the beach"></picture></td>
    <td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/screenshots/albums-dark.jpg"><img src="docs/images/screenshots/albums-light.jpg" alt="Albums with their covers and photo counts"></picture></td>
  </tr>
  <tr>
    <td>Search by description</td>
    <td>Albums</td>
  </tr>
</table>

<sub>Photos in the screenshots: Wikimedia Commons, public domain and CC0. Their dates were moved to look like a family library.</sub>

## Features

- Upload from the browser, files or whole folders, straight into an album, with previews made in the background and progress shown as it goes
- Upload from phones over WebDAV, with sync apps such as PhotoSync and FolderSync. A folder can be linked to an album
- Import from a folder on the NAS, which stays untouched. A repeated import skips the photos already imported or deleted
- Library folders: a share such as a Lightroom folder is read where it is, with no copy, and followed as files are added, edited, moved and deleted. A photo keeps its albums and tags when its file is edited or moved
- Tags, descriptions, dates and places from the XMP files that Lightroom, digiKam or Immich keep next to photos, in library folders and imports, and followed as they change in a library folder; keywords and descriptions inside the photos too
- A plugin for Lightroom Classic that brings the tags and descriptions changed here into its catalog
- Import from Google Takeout, straight from its `.zip` or `.tgz` parts: dates and places from Google, albums, descriptions, favorites, the archive and the trash, with edited copies shown over their originals
- A timeline that stays fast in large libraries, with a year scrubber and filters by date, tag, camera and lens
- A map of photos by where they were taken, with clusters that open their photos, on OpenStreetMap tiles (the browser asks OpenStreetMap for them, so it sees the visitor's IP address and the area viewed, never the photos)
- Memories: a strip above the timeline and a page with the photos taken on this day in earlier years, or on the closest day within three days
- Albums, personal tags, favorites, an archive, descriptions, bulk actions and a trash
- Sharing of photos and albums with all users or with specific ones, read-only for the recipient, who may be given the right to add their own photos to an album. Administrators see all users' photos, shared or not
- Public links to albums for people with no account, with an optional expiry and password, showing previews only
- Users created by the administrator, with no self-registration, and two roles: administrator and user
- Search by description and similar photos, with an optional ML service
- Export of the library with a command: originals under their own names, by album, with tags and descriptions in XMP files
- Nightly database dumps with a tested restore, request logs and the job queue on the administration page
- The interface in ten languages: English, Russian, Simplified Chinese, Spanish, Brazilian Portuguese, German, French, Japanese, Korean and Italian; light, dark and high contrast themes

Supported formats: JPEG, PNG, WebP, HEIC and TIFF photos, MP4 (including XAVC), MOV, 3GP, AVI, MKV and MTS (AVCHD) videos, and the motion of Google and Samsung motion photos and iPhone Live Photos. A Live Photo needs both of its files, which the browser's file picker does not hand over: see [Live Photos](docs/deployment.md#live-photos). Camera RAW formats include NEF, NRW, CR2, CR3, ARW, DNG (including Apple ProRAW), RAF, ORF, RW2, PEF, SRW and Phase One IIQ. Matched RAW + JPEG pairs appear as one item. See [RAW photos](docs/deployment.md#raw-photos). Browser playback depends on the video and audio codecs. Most browsers do not play AVI, MKV or MTS files or older codecs such as H.263: these are imported with a still image and can be downloaded.

## Requirements

- Docker with Compose 2.23 or later
- A `linux/amd64` or `linux/arm64` machine. The `arm64` image has not been tried on an ARM NAS yet
- 4 GB of memory. The optional ML service is extra: on an Intel N150's graphics it took up to 2.8 GB more while processing, and 4.2 GB on its first start, see [Search and people](docs/deployment.md#search-and-people). With the default settings, 4 GB for the containers alone, without the NAS's own system, was enough for a database of 150,000 photos and the heaviest files tried: a 200 MP TIFF, a 108 MP HEIC, RAW up to 177 MP and 4K HDR video. 2 GB ran out of memory on them
- An SSD for the database and the previews is recommended. Originals can stay on a hard disk

## Before you trust it with your photos

- **The nightly dump holds the database, not the photos.** Keep a second copy of the library folder and of the dumps off the NAS: a snapshot on the same pool is lost with the pool. See [Backups](docs/deployment.md#backups).
- **Originals are stored under names made from their content.** File names, albums, tags and descriptions are only in the database, so a copy of the library alone is a pile of unnamed files. To leave, [export](docs/deployment.md#exporting-the-library) it while the database is there. Photos in [library folders](docs/deployment.md#library-folders) keep their own names and places.

## Quick start

This runs release `0.9.0` with PostgreSQL and the nightly backup, over HTTPS. Run the commands on the NAS:

```sh
mkdir magellanica-photos && cd magellanica-photos
curl -fsSL -o docker-compose.yml \
  https://raw.githubusercontent.com/magellanica-app/magellanica-photos/v0.9.0/deploy/compose.image.yaml
(umask 077; cat > .env <<ENV
POSTGRES_PASSWORD=$(openssl rand -hex 24)
APP_DB_PASSWORD=$(openssl rand -hex 24)
MEDIA_TOKEN=$(openssl rand -hex 32)
IMAGE_TAG=0.9.0
ENV
)
mkdir -p data/library data/cache data/import data/folders data/tls
sudo chown 1000:1000 data/library data/cache data/tls
docker compose up -d
docker compose exec app magellanica-photos create-admin admin
```

The passwords are made for you and kept in `.env`, which only your user can read. The last command waits for the administrator's password. Then open `https://<address of the NAS>:10304/`; to use another port, set `HTTPS_PORT` in `.env`. The application makes its own certificate, so the browser warns about it once; you can also use [a certificate of your own](docs/deployment.md#a-certificate-of-your-own).

The [deployment guide](docs/deployment.md) covers the settings, TrueNAS, WebDAV, folder imports and backups. The `.env` above keeps you on this release, so `docker compose pull` alone brings nothing new: follow [Updating](docs/deployment.md#updating).

For tens of thousands of photos, prefer copying them to the NAS and running a folder scan over uploading through the browser.

## Documentation

- [Architecture](docs/architecture.md): decisions, processing, data model, access control and machine learning
- [Diagrams](docs/diagrams.md): the containers of an installation, the path of a photo from upload to search, and what leaves the machine
- [Roadmap](docs/roadmap.md): what is planned
- [Deployment](docs/deployment.md): installing and operating on the NAS
- [Development](docs/development.md): running locally, backend, migrations, frontend and test commands
- [Benchmark](docs/benchmark.md): measuring performance on the NAS
- [Changelog](CHANGELOG.md): changes in each release

## License

Copyright (c) 2026 Denis Mikhailychev and contributors.

[GNU Affero General Public License v3.0 only](LICENSE) (`AGPL-3.0-only`). If you run a modified version that others use over a network, offer them its source: point `SOURCE_URL` in `frontend/src/lib/source.ts` to your code.

Releases up to and including 0.5.0 were published under the MIT license; see [NOTICE](NOTICE.md).
