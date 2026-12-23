# Diagrams

Three diagrams of how Magellanica Photos is put together, in the spirit of the [C4 model](https://c4model.com): the containers of an installation, the path of a photo through them, and what leaves the machine. They are Mermaid, which GitHub draws in place, so they can be edited with the code. The decisions behind them are in [architecture.md](architecture.md), the settings in [deployment.md](deployment.md).

A box is a container (a process or a service), a cylinder is stored data, a dashed box is optional. Names such as `app` and `media` are the services of `deploy/compose.image.yaml`. They were checked against the code on 2026-12-19; when the code changes, change them with it.

## 1. Containers

```mermaid
flowchart TB
  browser["Browser<br/>Vue single-page app"]
  phone["Phone sync app or WebDAV client<br/>PhotoSync, FolderSync, Magellanica Sync"]
  public(["Visitor with a public album link"])

  subgraph host["The machine (Docker Compose)"]
    caddy["caddy<br/>HTTPS with its own certificate"]
    app["app<br/>Go binary: web interface, API, WebDAV,<br/>device routes, uploads in pieces, job workers"]
    media["media (several replicas)<br/>reads pictures and videos in a sandbox,<br/>no network"]
    pg[("postgres<br/>photos, users, albums, jobs, vectors")]
    backup["backup<br/>nightly database dump"]
    files[("Library and cache folders<br/>originals, previews")]
    imports[("Import and library folders<br/>mounted read-only")]
    dumps[("Backup folder")]
  end

  ml["ML service<br/>Python: embeddings, faces"]:::optional
  transcoder["Transcoder<br/>H.264 copies on the graphics"]:::optional
  idp["Sign-in provider<br/>OpenID Connect"]:::optional

  browser -->|HTTPS| caddy
  phone -->|HTTPS| caddy
  public -->|HTTPS| caddy
  caddy -->|HTTP, loopback| app
  app --> pg
  app -->|reads and writes| files
  app -->|reads| imports
  app <-->|"Unix socket, files passed as open descriptors"| media
  app -->|"HTTP, token: previews, query text"| ml
  app -->|"HTTP, token: paths of the files"| transcoder
  transcoder -->|"reads originals, writes copies"| files
  app -->|"OpenID Connect"| idp
  backup --> pg
  backup -->|reports free space| pg
  backup -->|writes dumps| dumps

  classDef optional stroke-dasharray: 5 5
```

Notes:

- **One application, several roles.** `app` serves the interface, the API, WebDAV (`/webdav`), the routes a paired phone uses (`/api/v1/device`, uploads in pieces under `/api/v1/device/uploads`) and public album links (`/api/v1/public`), and runs the job workers. The default queue has `WORKERS` workers (3 unless set), the `import` queue one; `ml`, `people`, `library`, `transcode` and `clean` have queues of their own. The `media` service is the same image started as `magellanica-photos media`.
- **`media` has no network.** It connects to the application over a socket, receives the files to read as open descriptors from read-only mounts, and sends back previews and metadata. Replicas are balanced by the application. It is off when `MEDIA_SOCKET` is empty, and the application then reads files itself. See [Reading files](architecture.md#reading-files).
- **Optional parts.** Search by description, similar photos and people need the ML service (`ML_URL`). Video copies need a transcoder with an image for the graphics (`TRANSCODER_URL`): it gets the paths of the original and of the copy and reads and writes the files itself, so it mounts the same library and cache. Without them the application works, with those features off. Signing in with a provider is set per provider.
- **Caddy** uses `tls internal`, a certificate from its own authority, so it needs no outside address. In `compose.image.yaml` it runs on the host network and proxies to `127.0.0.1:10303`, where `app` publishes its port 8080; the development `compose.yaml` proxies to `app:8080`. The application can also serve HTTPS itself (`HTTPS_ADDR`, see [HTTPS from the application](deployment.md#https-from-the-application)), and phones pair over HTTPS only.
- **Containers run read-only with no capabilities** (`read_only`, `cap_drop: ALL`, `no-new-privileges`). See [Container rights](deployment.md#container-rights).

## 2. From upload to search

```mermaid
flowchart LR
  src["Browser upload,<br/>WebDAV or phone upload,<br/>folder scan, Google Takeout"]

  subgraph ingest["Ingest (one path for every source)"]
    stream["Stream to a temporary file,<br/>SHA-256 on the way"]
    dedupe{"Already in this<br/>user's library?"}
    store["Rename to originals/{owner}/<br/>{sha[:2]}/{sha}.{ext}"]
    tx["One transaction:<br/>photo record + process_photo job"]
  end

  subgraph worker["River worker (queue in postgres)"]
    parse["Read through parse.Parser"]
    meta["EXIF, rotation, sRGB"]
    prev["Previews: grid 400 px,<br/>viewer 2048 px, WebP"]
    ready["Photo is ready:<br/>timeline, albums, map, memories"]
  end

  mediasvc["media replica<br/>(sandboxed)"]
  video["Video: poster frame; H.264 copy by the transcoder<br/>on upload or when opened, by the setting"]:::optional
  embed["embed_photos job, every minute:<br/>viewer previews in batches"]:::optional
  faces["scan_people job, every minute:<br/>viewer previews to /faces"]:::optional
  people[("Faces, grouped<br/>into people")]:::optional
  mlsvc["ML service"]:::optional
  vec[("Vectors in postgres<br/>pgvector")]:::optional
  search["Search by description:<br/>text to vector, nearest photos<br/>the user can see"]:::optional
  similar["find_similar job, every minute:<br/>hash of the viewer preview,<br/>compared with the vectors"]

  src --> stream --> dedupe
  dedupe -->|yes| skip["Skip"]
  dedupe -->|no| store --> tx --> parse
  parse <--> mediasvc
  parse --> meta --> prev --> ready
  parse --> video
  prev -.->|previews| embed --> mlsvc --> vec
  prev -.->|previews| faces --> mlsvc
  faces --> people
  vec --> search
  vec --> similar
  prev --> similar

  classDef optional stroke-dasharray: 5 5
```

Notes:

- **Originals are never changed.** A file is stored under its hash, and the previews are made from it in the cache. Deduplication is per user. See [Ingest and processing](architecture.md#ingest-and-processing).
- **The queue is in PostgreSQL** (River), so a job added in the same transaction as the photo cannot be lost, and processing resumes where it stopped after a restart. Bulk imports run at low priority.
- **Every read goes through `parse.Parser`.** A test fails on any other call into the code that decodes pictures or videos, so the sandbox cannot be bypassed by accident.
- **Faces take the same road.** The `scan_people` job sends viewer previews to the ML service and writes the faces it finds; they are grouped into people by a job of their own, `regroup_people`, and People shows them.
- **Search needs the ML service twice:** to embed the previews when they are ready, and to embed the text of a query. Similar photos compare vectors already stored, so they need the service only to have made them.

## 3. What leaves the machine

```mermaid
flowchart LR
  subgraph inside["Your machine and your network"]
    app["app"]
    media["media<br/>no network at all"]
    pg[("postgres")]
    files[("Photos and previews")]
    ml["ML service"]:::optional
    tc["Transcoder"]:::optional
    app --- pg
    app --- files
    app <-->|socket| media
    app -.->|"previews and query text out, vectors back<br/>HTTP + token"| ml
    app -.->|"paths of video files<br/>HTTP + token, files shared by mounts"| tc
  end

  subgraph out["Outside"]
    osm["OpenStreetMap tile servers"]
    idp["Sign-in provider<br/>(only if configured)"]:::optional
    registry["GitHub Container Registry<br/>(only to install and update)"]
  end

  browser["A visitor's browser"]
  browser -->|"map tiles: IP address and the area viewed,<br/>never the photos. Off when locations are hidden<br/>or nothing has a location"| osm
  app -.->|"OpenID Connect discovery and sign-in"| idp
  registry -.->|"image pulls"| host["Docker on the machine"]

  classDef optional stroke-dasharray: 5 5
```

What this shows, and what it does not:

- **The application itself sends no photo, preview, metadata, telemetry or update check to anyone.** The only outgoing requests in the Go code are to the ML service, the transcoder and a sign-in provider (OpenID Connect discovery and token exchange), each at an address the administrator sets, and the `load-places` command, run by hand, which downloads the GeoNames files and sends nothing about the library. The web page's Content-Security-Policy (`internal/api/headers.go`) lets the browser contact only the application itself and `tile.openstreetmap.org`.
- **The map is the one thing the visitor's browser asks others for.** The map page requests tiles from `tile.openstreetmap.org`, so OpenStreetMap sees the visitor's IP address and the area viewed. An administrator can hide locations, and the page then asks for nothing. See the [README](../README.md).
- **The ML service and the transcoder travel over HTTP with a token.** Keep them on the home network or behind HTTPS: previews go to the first and face vectors, which are biometric data, come back from it, and the application warns at start when `ML_URL` or `TRANSCODER_URL` is a plain `http` address of another machine. See [Search and people](deployment.md#search-and-people).
- **Backups stay where you put them.** The nightly dump is written to `BACKUP_DIR`; copying it off the machine is up to you. See [Backups](deployment.md#backups).
- **Public album links** serve previews and videos without their metadata, never originals, with an optional expiry and password, and are the only part meant to be reached by people with no account. Putting the application on the internet is the administrator's decision; see the [security policy](../SECURITY.md) and [Public links to albums](deployment.md#public-links-to-albums).
- **Docker images** come from GitHub Container Registry when you install or update; the application does not pull them.
