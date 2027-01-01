# Development

## Requirements

- Docker
- Go 1.27
- Node.js 24 and pnpm 12
- Google Chrome, for `make e2e`
- libvips, LibRaw, pkg-config, exiftool and ffmpeg: `brew install vips libraw pkg-config exiftool ffmpeg`. The Docker build backports Debian’s LibRaw 0.22.3 package to trixie for RAW decoding.
- uv, for the ML service: `brew install uv`

The backend links against libvips and LibRaw through cgo, so it needs a working C toolchain on the host. Homebrew's `libraw.pc` asks for `-Xpreprocessor -fopenmp`, which Go refuses with "invalid flag in pkg-config --libs"; `make dev-backend` allows it, and a `go build` or `go test` on the host needs `CGO_LDFLAGS_ALLOW='-Xpreprocessor|-fopenmp'`.

Videos are processed with `ffprobe` and `ffmpeg` run as separate processes. Without them the server warns at the start, and videos wait in the queue until processing gives up on them. Homebrew's ffmpeg has no `zscale` filter, so on the host the posters of HDR videos, such as an iPhone's, are not tone mapped and look grey; the image has it.

The host may have a newer libvips than production: Homebrew has 8.18, while the image has 8.16 from Debian. Run `make test` before pushing, as it uses the same versions as the image.

### macOS: linker errors

On macOS, cgo builds can fail with an error like this:

```
ld: multiple errors: tapi error: malformed file
.../SDKs/MacOSX27.0.sdk/usr/lib/libSystem.B.tbd:4:20: error: unknown architecture
```

It means that the Command Line Tools are older than the macOS SDK selected by default. Check the versions with `ld -v` and `xcrun --show-sdk-path`.

The fix is to update the Command Line Tools through System Settings or `softwareupdate`. Until then, select an older SDK that the installed tools understand:

```sh
ls /Library/Developer/CommandLineTools/SDKs
export SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX26.sdk
```

With an older SDK, the linker prints many `was built for newer 'macOS' version` warnings. They are harmless, and the binary works.

Run `make help` to list all `make` targets. All commands below run from the repository root.

## Running locally

Run each of these in its own terminal:

```sh
make dev-db         # PostgreSQL on port 5432
make dev-admin LOGIN=admin   # once: create an administrator, then type a password and press Enter
make dev-backend    # applies migrations, then serves the API on port 8080
make dev-frontend   # Vite dev server over HTTPS on port 443, also reachable from the local network
```

Open <https://localhost> and accept the browser's warning about the certificate. Vite proxies `/api` and `/webdav` to the backend.

The dev server uses HTTPS because sync apps such as FolderSync connect only over it. `make dev-frontend` first runs `make dev-cert`, which makes a self-signed certificate with `openssl` once, for `localhost` and the machine's current IP addresses, and keeps it in `deploy/data/dev-tls`. `make dev-clean` leaves it there. After the machine gets a new address, delete that folder to make a new certificate. In FolderSync, turn on "Allow self-signed certificate". macOS lets any user listen on port 443.

The development database lives in a Docker volume and the photos in `deploy/data/dev`, so they survive restarts. To try a folder scan, put photos in `deploy/data/dev/import`. To start over, stop the database and run `make dev-clean`.

## Backend

| Task | Command |
|---|---|
| Run the server | `make dev-backend` |
| Build the server | `cd backend && go build ./cmd/magellanica-photos` |
| Format the code | `cd backend && gofmt -w .` |
| Add a Go dependency | `cd backend && go get <module>@<version> && go mod tidy` |

The server reads its settings from environment variables:

| Variable | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | required | PostgreSQL connection URL |
| `HTTP_ADDR` | `:8080` | Listen address |
| `LIBRARY_DIR` | `/data/library` | Original photos |
| `CACHE_DIR` | `/data/cache` | Previews |
| `IMPORT_DIR` | `/data/import` | The folder that scans read from. Only read, never changed |
| `FOLDERS_DIR` | `/data/folders` | The mount of library folders, read where they are. Written only to delete files, in folders that allow it |
| `IMPORT_STABLE_SECONDS` | `60` | How long a file must stay unchanged before a scan imports it |
| `WORKERS` | `3` | Photos processed at once |
| `MAX_MEGAPIXELS` | `250` | The largest picture that is decoded; a larger one fails processing |
| `MEDIA_SOCKET` | empty | Socket on which replicas of `magellanica-photos media` connect to read the pictures and videos. Empty: the application reads them itself, as `make dev-backend` does |
| `MEDIA_TOKEN` | empty | At least 16 characters, shared with the media service |
| `LIBRARY_RO_DIR`, `CACHE_RO_DIR` | empty | Read-only mounts of the library and the cache, required with `MEDIA_SOCKET` |
| `FOLDERS_RO_DIR` | `FOLDERS_DIR` | A read-only mount of the library folders, required with `MEDIA_SOCKET` if `FOLDERS_DIR` can be written |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. `debug` logs every request |
| `LOG_FORMAT` | `text` | `text` or `json` |
| `COOKIE_INSECURE` | unset | Set to `true` to allow the session cookie over plain HTTP. For local development and the e2e stack |
| `ML_URL` | unset | Address of the ML service, such as `http://mac.local:8090`. Without it search by description is off. `make dev-backend` sets `http://127.0.0.1:8090` |
| `ML_TOKEN` | unset | Bearer token the ML service requires, if it was started with one |
| `ML_MODEL` | `google/siglip2-base-patch16-384@1` | The model whose vectors the application uses, as the service's `/health` names it. A service with another model is not used. Changing it makes the application embed all photos again |
| `TRANSCODER_URL` | unset | Address of the transcoder, such as `http://transcoder:8091`, which makes H.264 copies of videos on the graphics. Without it no copies are made. See [Video copies](deployment.md#video-copies) |
| `TRANSCODER_TOKEN` | unset | Bearer token the transcoder requires; needed with `TRANSCODER_URL` |

### Database and migrations

Migrations live in `backend/db/migrations` and are embedded in the binary. The server applies pending ones on every start, including the migrations of the River job queue.

| Task | Command |
|---|---|
| Create a migration | `make migration NAME=add_albums` |
| Apply pending migrations | `make dev-migrate` |
| Show migration status | `make dev-goose ARGS=status` |
| Roll back the last migration | `make dev-goose ARGS=down` |
| Apply rolled back migrations | `make dev-goose ARGS=up` |
| Open psql | `make dev-psql` |
| Regenerate Go code after changing `db/queries` or the schema | `make sqlc` |

`make dev-goose` manages only the application's migrations, not River's.

A permanently deleted photo keeps its row in `photos`, with `purged_at` set and `deleted_at` still set. Queries that filter on `deleted_at IS NULL` leave it out by themselves, but a query about the trash must also check `purged_at IS NULL`.

A new migration file has an empty `Up` and `Down` section, and both must be filled in. Change only migrations that have not been merged yet. After that, add a new one.

### API

`api/openapi.yaml` is the contract between the backend and the frontend. Change it first, then:

1. Update the handlers in `backend/internal/api`. They are written by hand.
2. Run `make api-types` to regenerate the frontend types, and commit the result.

## ML service

`ml/` holds the ML service: Python, FastAPI and PyTorch, with dependencies managed by uv. It runs natively, as Docker on macOS has no access to the GPU. `make ml-image` builds its container image from `deploy/Dockerfile.ml`, which CI publishes, see [Search and people](deployment.md#search-and-people).

| Task | Command |
|---|---|
| Run the service | `make ml` |
| Run it with a token | `ML_TOKEN=<token> make ml` |
| Add a dependency | `cd ml && uv add <package>` |

The first start downloads the model from Hugging Face, about 1.5 GB, into `~/.cache/huggingface`. The service picks CUDA, then Apple's GPU (MPS), then the CPU. It listens on all interfaces, so the NAS can reach it; set `ML_TOKEN` there and on the service when it runs outside your own machine.

`ML_MODEL` on the service picks a Hugging Face model of the SigLIP 2 family, by default `google/siglip2-base-patch16-384`. The application's `ML_MODEL` must then name it too, with the `@` suffix the service reports. The default model is loaded at a fixed revision, `REVISIONS` in `ml/server.py`; `ML_MODEL_REVISION` on the service sets another, or the revision of another model. A revision with other weights gives other vectors under the same name, so it also needs a new `PREPROCESSING_VERSION` there, which makes the application embed all photos again.

Text search leaves out photos less similar to the query than a threshold the service gives for its model: `MIN_SIMILARITY` in `ml/server.py`, or `ML_MIN_SIMILARITY` on the service to try another value. A model without one returns the nearest photos, matching or not. To calibrate a new model, look at the distances of the photos `/api/v1/search` returns for queries with known answers and put the threshold between the last match and the first unrelated photo.

Once the service is up, the application finds it within 30 seconds and embeds all processed photos in the background. The administration page shows the progress. The service has no automated tests during the stage 7 spike; the backend tests use a fake service.

On an Intel machine, `ML_OPENVINO=CPU` or `ML_OPENVINO=GPU` runs the model with OpenVINO instead of PyTorch, with the same vectors. The first start converts the model into the Hugging Face cache. The graphics need Intel's OpenCL runtime on the host, and in a container the render node and its group.

### Face inference

The existing ML service can optionally detect faces and compute face vectors on its host CPU. Enable it on a trusted home-network host with `ML_FACES=1` and an `ML_TOKEN`:

```sh
ML_TOKEN=<token> ML_FACES=1 make ml
```

`ML_FACES=1` makes `make ml` install the `faces` extra, and the service downloads both ONNX files with their licenses into the Hugging Face cache on its first start and refuses files whose SHA-256 differs from the table below. To run without internet, download the files yourself and set both paths instead; the paths take precedence over the download.

| Model file | SHA-256 |
|---|---|
| [`face_detection_yunet_2023mar.onnx`](https://huggingface.co/opencv/face_detection_yunet/blob/main/face_detection_yunet_2023mar.onnx) | `8f2383e4dd3cfbb4553ea8718107fc0423210dc964f9f4280604804ed2552fa4` |
| [`face_recognition_sface_2021dec.onnx`](https://huggingface.co/opencv/face_recognition_sface/blob/main/face_recognition_sface_2021dec.onnx) | `0ba9fbfa01b5270c96627c4ef784da859931e02f04419c829e83484087c34e79` |

```sh
ML_FACE_DETECTOR=/path/to/face_detection_yunet_2023mar.onnx \
ML_FACE_RECOGNIZER=/path/to/face_recognition_sface_2021dec.onnx \
ML_TOKEN=<token> make ml ML_UV_ARGS='--extra faces'
```

Without `ML_FACES` and the paths, `make ml` runs the existing text and image model alone. Keep the model licenses with weights downloaded by hand. [YuNet license](https://huggingface.co/opencv/face_detection_yunet/blob/main/LICENSE) and [SFace license](https://huggingface.co/opencv/face_recognition_sface/blob/main/LICENSE).

Authenticated `GET /health` advertises a `faces` object when face inference is enabled. The authenticated `POST /faces` accepts one viewer preview up to 16 MiB. The application sends the stored WebP or JPEG, including for RAW photos. For RAW + JPEG pairs it scans the visible JPEG photo's viewer preview. It returns the face model identifier and a list of faces with normalized left, top, width and height coordinates, a 128-element unit vector, the detector's `score`, and `retry` when only the contrast retry found the face. `/health` reports the retry's least score as `faces.retryFloor` (null when the retry is off). The identifier includes the weight hashes, OpenCV version and preprocessing revision. When the first pass (confidence 0.9) finds nothing, the service retries with enhanced contrast at confidence `ML_FACE_FALLBACK_SCORE` (default 0.6; 0 turns the retry off). If that also finds nothing and the long edge is under 1600 px, it retries again at twice the size. The retry also finds faces in flowers and leaves, so the application groups a retry face only from the administrator's setting (People on the administration page, 0.75 by default); faces under it keep their vector and no group, and changing the setting regroups every owner's faces. Migration 00048 asks for a regrouping of every owner at the next start. The service must report `faces.scores`; an older one is treated as having no face model, so update it together with the application. A face scanned while a regrouping computes keeps the group the scan gave it until the next regrouping. A new face joins the group whose three nearest faces have the smallest mean distance under 0.50, never a group that already holds a face of the same photo. Logs → ML shows face recognition availability and the 50 most recent scans. Administrators can look up a specific photo by ID to see whether it is eligible, waiting, failed, or completed with a face count. Service outages pause scanning and leave the photo eligible for the next run. Frames and vectors are processed in memory. Configure the application with the same token and the home service URL. The scheduler queues a scan every minute while the last health check reports a supported face model and the application has an ML token. Scans include eligible photos already in the library. Each owner can browse and correct their groups under People even when the ML service is offline.

## Frontend

| Task | Command |
|---|---|
| Install dependencies | `cd frontend && pnpm install` |
| Run the dev server | `make dev-frontend` |
| Make the dev server's certificate | `make dev-cert` |
| Check types | `cd frontend && pnpm exec vue-tsc --noEmit` |
| Build for production | `cd frontend && pnpm build` |
| Regenerate API types | `make api-types` |

TypeScript stays on version 5, because `vue-tsc` does not work with version 7 yet.

### Interface text

Every string the interface shows lives in `frontend/src/i18n/en.ts`, the source, and in one file per other language (`ru`, `zh`, `es`, `pt`, `de`, `fr`, `ja`, `ko`, `it`), read through vue-i18n. Write the English text in `en.ts` and its translation in every other file under the same key, and show it with `t('group.key')` imported from `src/i18n`. The type check fails on a key that is missing from any of them or mistyped in a `t()` call.

- Parameters are written `{name}` and passed as `t('key', { name })`. A count chooses the plural form with `t('key', n)`, by the language's CLDR rules: English, German, Spanish, French, Italian and Portuguese write `one | other`, Russian `one | few | many`, Chinese, Japanese and Korean a single form; `{n}` is the count.
- French and Italian text uses the typographic apostrophe (’), as a straight one ends the string.
- To add a language, add its file, its code to `languages` and `intlLocales` in `src/i18n/index.ts`, Vuetify's locale, the code to the `Language` enum in `api/openapi.yaml`, `languages` in `backend/internal/api/users.go` and a migration widening the check on `users.language`.
- vue-i18n gives `{`, `}`, `@`, `$` and `|` a meaning in messages, so a literal one is written as `{'@'}`.
- Dates and numbers go through `formatDate` and `formatDateTime` in `src/i18n`, or `intlLocale` for other `Intl` calls, so that they follow the interface language rather than the browser's.
- API errors stay in English. `src/i18n/apiErrors.ts` matches the messages the interface knows and shows its own text for them; pass any API error through `apiError()`. When a backend error message changes, change its pattern there too.
- Vuetify's own texts, such as "No data available", come from Vuetify's locales and follow the same language.

## Tests

| Task | Command |
|---|---|
| All backend tests, with PostgreSQL | `make test` |
| One package, on the host | `cd backend && go test ./internal/web` |
| Everything on the host, against a scratch database | see below |
| Selected tests in a container | see below |
| The main flow in a browser | `make e2e` |
| The Lightroom plugin, with a stand-in for the SDK | `make lightroom-test` |
| Regenerate image fixtures | `make fixtures` |
| Known vulnerabilities in dependencies | `make audit` |
| Known vulnerabilities in the published image | `make audit-image` |

To run everything on the host, use a scratch database rather than the development one:

```sh
docker run -d --rm --name magellanica-photos-test-db -p 127.0.0.1:5433:5432 -e POSTGRES_PASSWORD=test pgvector/pgvector:pg18-trixie
cd backend && TEST_DATABASE_URL=postgres://postgres:test@localhost:5433/postgres go test ./...
docker stop magellanica-photos-test-db
```

To run selected tests in a container:

```sh
docker compose -f deploy/compose.test.yaml run --rm --build test go test -count=1 -v -run TestRender ./internal/media
docker compose -f deploy/compose.test.yaml down --volumes
```

Things to know:

- Without `TEST_DATABASE_URL`, the database tests are skipped, and `go test` still reports `ok`. `make test` sets it.
- Each test creates and drops its own database next to the one in `TEST_DATABASE_URL`, so tests run in parallel without interfering. `TestMigrate` in `./db` uses that database directly and leaves the schema in place.
- API, job and database tests need `TEST_DATABASE_URL`, including on the host. The job tests also need exiftool.
- The frontend has no unit tests. Its automated checks are type checks, the build and `make e2e`.

### Known vulnerabilities

`make audit` runs [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck), which reports the known vulnerabilities in the Go standard library and modules that the programs can reach, and `pnpm audit` for the frontend. It runs on the host with the C libraries of `make dev-backend`, and asks the Go and npm vulnerability services. Run it before a release and now and then in between. It does not look at the image.

`make audit-image` scans the published image with [Grype](https://github.com/anchore/grype) (`brew install grype`): the Debian packages, such as libvips, which only a new build of the image updates, the ffmpeg built from its release and the Go modules in the programs. It lists the findings that have a fixed version and fails on those rated high or worse. Grype does not recognise every build of ffmpeg inside an image, so the target also looks up the version `deploy/Dockerfile` of the checkout names. A finding says that the version is affected, not that the application reaches the code: ffmpeg, for one, is built with only a few of its parts.

### Browser test

`make e2e` builds the production image, starts it with a throwaway database on port 18080, runs `frontend/e2e/main-flow.mjs` in the installed Google Chrome, and removes everything afterwards. It does not touch the development data, and it can run while `make dev-db` is up. The first run takes a few minutes to build the image.

It covers one path through the application: upload, selection, albums, tags, search, sharing with a second user, the trash and a folder scan. Add a step when a stage adds something to that path, and leave details to the backend tests. Run it before pushing a change to the interface.

On failure it prints the failed step and saves a screenshot to `frontend/e2e/results/`. To watch it run, set `E2E_HEADED=1`.

## CI

`.github/workflows/ci.yml` builds the production image, which includes the frontend type checks and build and the backend build. On pull requests it only builds it for `linux/amd64`. On pushes to `master` and of version tags it builds `linux/amd64` and `linux/arm64`, each on a runner of its own architecture, and publishes both to `ghcr.io/magellanica-app/magellanica-photos` as one image:

- a push to `master` tags it `latest` and `sha-<commit>`;
- a tag `vX.Y.Z` tags it `X.Y.Z`, `X.Y` and `sha-<commit>`, leaves `latest` alone and creates a GitHub release.

The transcoder's images, the `transcoder-intel` and `transcoder-amd` targets of `deploy/Dockerfile`, are built only by hand, so that pushes do not make large images each time, and published to `ghcr.io/magellanica-app/magellanica-photos-transcoder`. They are `linux/amd64` only. Start them with `gh workflow run ci.yml` or "Run workflow" in the Actions tab: from `master` they move `latest-intel` and `latest-amd`, and from a tag (`gh workflow run ci.yml --ref v0.1.0`) they add `0.1.0-intel` and `0.1.0-amd`. Started from any other branch, they fail before building. To build one locally, run `docker build --platform linux/amd64 --target transcoder-intel -f deploy/Dockerfile .`. The transcoder is `backend/cmd/magellanica-photos-transcoder`, built without cgo, and what differs between makers of graphics lives in a file per vendor in `backend/internal/vaapi`.

Only the publishing jobs can write packages, and only the release job can write to the repository. The actions are pinned to commits, with the version in a comment. Dependabot (`.github/dependabot.yml`) proposes updates of them and of the dependencies once a month; its pull requests only build the image, so run the tests before merging one.

`make e2e` runs the browser test with the media service, whose warm processes the test turns on in its first steps; `E2E_MEDIA_WARM= make e2e` leaves them off, and `E2E_MEDIA_SOCKET= make e2e` runs it with the application reading the files itself.

The publishing jobs build the stages of the running images without the cache (`no-cache-filters`), so that their Debian packages are current.

The image shows what it was built from beside the link to the source code. The publishing jobs and `make image` pass the output of `git describe` as the build argument `VERSION`; a build without it, such as the dev server or a compose build, shows `dev`.

Tests do not run in CI, so run `make test` and, for interface changes, `make e2e` before pushing. On an Apple Silicon Mac, `make e2e` builds and runs the `linux/arm64` image.

### Releases

Versions follow [semantic versioning](https://semver.org/), starting at `0.1.0`. Changes go under "Unreleased" in `CHANGELOG.md` as they are made. To release, on an up-to-date `master` with no uncommitted changes:

```sh
make release VERSION=0.1.0
git push --follow-tags
```

`make release` turns "Unreleased" into `## 0.1.0 - <today>`, starts a new empty "Unreleased" above it, pins the version in the README's quick start, `deploy/compose.image.yaml` and the TrueNAS YAML of `docs/deployment.md`, commits them as "Release 0.1.0" and tags the commit `v0.1.0`. It pushes nothing, so the commit and the tag can still be dropped with `git tag -d v0.1.0` and `git reset --hard HEAD~1`. It stops if the "Unreleased" section is empty or the tag exists.

On the tag, CI runs `make test` and, if it passes, publishes the image with the version tags and creates the release with that section of `CHANGELOG.md` as its notes. Do not create the release on GitHub or with `gh release create`: the release job would then fail, as the release would exist already. A version with a hyphen, such as `0.2.0-rc.1`, becomes a pre-release and gets no `X.Y` tag.

## Activity journal

Changes of access (users, passwords, sessions, phones, sharing, public links),
deletions for good, library folders, imports, settings, web logins and
authenticated uploads are recorded in PostgreSQL, with who did it and on what;
nothing removes old records. A deployment can set `ACTIVITY_MAINTENANCE_TOKEN` to a random
secret. A login carrying the matching `X-Activity-Maintenance` header is
excluded from the journal and still authenticates normally. Keep the secret
private.

Administrators see the same summary and the newest events on the Activity journal page, from the account menu. Run this query as an operator to summarize the last 30 days by Berlin
calendar day. An upload accepted by ingest can have an error HTTP status
if a later step failed. The session count covers sessions with a correlation
ID and at least one new or restored upload.

```sql
SELECT (occurred_at AT TIME ZONE 'Europe/Berlin')::date AS day,
       count(*) FILTER (WHERE action = 'login' AND outcome = 'succeeded') AS logins,
       count(*) FILTER (WHERE action = 'login' AND outcome = 'rejected') AS rejected_logins,
       count(*) FILTER (WHERE action = 'login' AND outcome = 'invalid_request') AS invalid_logins,
       count(*) FILTER (WHERE action = 'login' AND outcome = 'error') AS login_errors,
       count(*) FILTER (WHERE action = 'upload' AND outcome = 'accepted') AS new_files,
       count(*) FILTER (WHERE action = 'upload' AND outcome = 'duplicate') AS duplicates,
       count(*) FILTER (WHERE action = 'upload' AND outcome = 'restored') AS restored,
       count(*) FILTER (WHERE action = 'upload' AND outcome = 'rejected') AS rejected_uploads,
       count(*) FILTER (WHERE action = 'upload' AND http_status >= 500) AS upload_errors,
       count(DISTINCT session_id) FILTER (
           WHERE action = 'upload' AND outcome IN ('accepted', 'restored')
       ) AS sessions_with_uploads
FROM activity.events
WHERE occurred_at >= now() - interval '30 days'
GROUP BY 1
ORDER BY 1 DESC;
```
