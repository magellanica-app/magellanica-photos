.PHONY: help audit audit-image dev-db dev-clean dev-admin dev-migrate dev-goose dev-psql migration dev-backend dev-frontend dev-cert ml test e2e image release bench fixtures api-types sqlc lightroom-test

COMPOSE_TEST = docker compose -f deploy/compose.test.yaml
COMPOSE_E2E = docker compose -f deploy/compose.e2e.yaml
E2E_PASSWORD = e2e-password
DEV_DATABASE_URL = postgres://photos:photos@localhost:5432/photos
BENCH_OUT ?= .bench
ML_PORT ?= 8090
# ML_FACES=1 turns on face inference, with the OpenCV extra it needs.
ML_UV_ARGS ?= $(if $(filter 1 true yes,$(ML_FACES)),--extra faces,) $(if $(ML_OPENVINO),--extra openvino,)
# The volume keeps its old name so that existing development databases survive the
# rename to Magellanica Photos.
DEV_DB_VOLUME = fuchsia-photos-dev-db
DEV_DATA = $(CURDIR)/deploy/data/dev
# Outside DEV_DATA, so that dev-clean keeps the certificate phones accepted.
DEV_TLS = $(CURDIR)/deploy/data/dev-tls
DEV_ENV = DATABASE_URL=$(DEV_DATABASE_URL) LIBRARY_DIR=$(DEV_DATA)/library CACHE_DIR=$(DEV_DATA)/cache IMPORT_DIR=$(DEV_DATA)/import FOLDERS_DIR=$(DEV_DATA)/folders COOKIE_INSECURE=true TOTP_KEY=development-only-totp-key-0123456789 ML_URL=http://127.0.0.1:$(ML_PORT)

# Keep the version in step with backend/go.mod. Without cgo and the other
# database drivers, the CLI builds on macOS and needs no C toolchain.
GOOSE = cd backend && CGO_ENABLED=0 go run \
	-tags 'no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_turso no_vertica no_ydb' \
	github.com/pressly/goose/v3/cmd/goose@v3.29.0 -dir db/migrations

help:
	@echo "dev-db        start PostgreSQL for local development on port 5432"
	@echo "dev-clean     delete the development database and photos"
	@echo "dev-admin     create an administrator in dev-db, for example LOGIN=admin"
	@echo "dev-migrate   apply pending migrations to dev-db"
	@echo "dev-goose     run a goose command on dev-db, for example ARGS=status"
	@echo "dev-psql      open psql in dev-db"
	@echo "migration     create a migration file, for example NAME=add_albums"
	@echo "dev-backend   run the server locally against dev-db"
	@echo "dev-frontend  run the Vite dev server over HTTPS on port 443"
	@echo "ml            run the ML service on this machine, on port 8090 of all interfaces"
	@echo "test          run backend tests in a container with PostgreSQL"
	@echo "audit         look for known vulnerabilities in the Go and frontend dependencies"
	@echo "audit-image   scan the published image with Grype, or AUDIT_IMAGE"
	@echo "e2e           run the main flow in Chrome against the production image"
	@echo "image         build the production image for the NAS (PLATFORM=linux/amd64 by default)"
	@echo "release       commit CHANGELOG.md for a version and tag it, for example VERSION=0.1.0"
	@echo "bench         run the benchmark on samples/, BENCH_OUT sets the disk under test"
	@echo "fixtures      regenerate the image fixtures of internal/media"
	@echo "api-types     regenerate frontend types from api/openapi.yaml"
	@echo "sqlc          regenerate backend/internal/store from db/queries"

dev-db:
	docker run --rm --name magellanica-photos-dev-db -p 127.0.0.1:5432:5432 -v $(DEV_DB_VOLUME):/var/lib/postgresql \
		-e POSTGRES_USER=photos -e POSTGRES_PASSWORD=photos -e POSTGRES_DB=photos pgvector/pgvector:pg18-trixie

dev-clean:
	docker volume rm $(DEV_DB_VOLUME)
	rm -rf "$(DEV_DATA)"

dev-admin:
	cd backend && $(DEV_ENV) go run ./cmd/magellanica-photos create-admin $(LOGIN)

dev-migrate:
	cd backend && $(DEV_ENV) go run ./cmd/magellanica-photos migrate

dev-goose:
	$(GOOSE) postgres $(DEV_DATABASE_URL) $(ARGS)

migration:
	$(GOOSE) -s create $(NAME) sql

dev-psql:
	docker exec -it magellanica-photos-dev-db psql -U photos photos

# The libraw.pc of Homebrew asks for -Xpreprocessor -fopenmp, which cgo refuses
# unless it is allowed.
HOST_CGO = CGO_LDFLAGS_ALLOW='-Xpreprocessor|-fopenmp'

# Known vulnerabilities in the dependencies. govulncheck reports those in code the
# programs can reach, and needs the same C libraries as dev-backend. Both run, and
# the target fails if either finds something.
GOVULNCHECK_VERSION = v1.10.0

audit:
	status=0; \
	(cd backend && $(HOST_CGO) go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...) || status=1; \
	(cd frontend && pnpm audit) || status=1; \
	exit $$status

# Known vulnerabilities in the image, the Debian libraries and ffmpeg included, for
# which a fix exists. It reads the image from the registry, so it needs Grype alone;
# AUDIT_IMAGE=docker:magellanica-photos:latest looks at a local build.
AUDIT_IMAGE ?= registry:ghcr.io/magellanica-app/magellanica-photos:latest
AUDIT_PLATFORM ?= linux/amd64

# Grype does not recognise every build of ffmpeg inside an image, so the version this
# checkout builds is also looked up by its name.
FFMPEG_VERSION = $(shell sed -n 's/^ARG FFMPEG_VERSION=//p' deploy/Dockerfile)

audit-image:
	@status=0; \
	grype $(AUDIT_IMAGE) --platform $(AUDIT_PLATFORM) --only-fixed --fail-on high || status=1; \
	echo "ffmpeg $(FFMPEG_VERSION), as deploy/Dockerfile names it:"; \
	grype "cpe:2.3:a:ffmpeg:ffmpeg:$(FFMPEG_VERSION):*:*:*:*:*:*:*" --only-fixed --fail-on high || status=1; \
	exit $$status

dev-backend:
	mkdir -p "$(DEV_DATA)/import" "$(DEV_DATA)/folders"
	cd backend && $(DEV_ENV) $(HOST_CGO) go run ./cmd/magellanica-photos serve

# Sync apps such as FolderSync connect only over HTTPS, so the dev server
# serves it on the standard port with a self-signed certificate, made once.
dev-frontend: dev-cert
	cd frontend && DEV_TLS_DIR="$(DEV_TLS)" pnpm dev --port 443 --strictPort

dev-cert: $(DEV_TLS)/cert.pem

# Natively rather than in Docker, which has no GPU access on macOS. Set
# ML_TOKEN to require a token. Without it the service listens to this machine
# alone; a server the NAS calls over the network needs one,
# and ML_FACES=1 with it to find faces for People.
ml:
	cd ml && uv run $(ML_UV_ARGS) uvicorn server:app --host $(if $(ML_TOKEN),0.0.0.0,127.0.0.1) --port $(ML_PORT)

$(DEV_TLS)/cert.pem:
	mkdir -p "$(DEV_TLS)"
	san="DNS:localhost,IP:127.0.0.1"; \
	for ip in $$(ifconfig 2>/dev/null | awk '/inet / && $$2 != "127.0.0.1" {print $$2}'); do san="$$san,IP:$$ip"; done; \
	openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=Magellanica Photos dev" \
		-addext "subjectAltName=$$san" -keyout "$(DEV_TLS)/key.pem" -out "$(DEV_TLS)/cert.pem"

test:
	$(COMPOSE_TEST) up --build --abort-on-container-exit --exit-code-from test test; \
	status=$$?; $(COMPOSE_TEST) down --volumes; exit $$status

e2e:
	$(COMPOSE_E2E) up --build --detach --wait app media; \
	status=$$?; \
	if [ $$status -eq 0 ]; then \
		for i in $$(seq 60); do curl -sf http://127.0.0.1:18080/api/v1/health >/dev/null && break; sleep 1; done; \
		printf '%s\n' "$(E2E_PASSWORD)" | $(COMPOSE_E2E) exec -T app magellanica-photos create-admin admin && \
		(cd frontend && E2E_PASSWORD="$(E2E_PASSWORD)" pnpm e2e); \
		status=$$?; \
	fi; \
	if [ $$status -ne 0 ]; then $(COMPOSE_E2E) logs --tail 30 app media; fi; \
	$(COMPOSE_E2E) down --volumes; exit $$status

PLATFORM ?= linux/amd64

# What the image is built from, shown in the interface. VERSION belongs to release.
VERSION_ARG = --build-arg VERSION="$$(git describe --tags --match 'v*' --long --abbrev=7 --always --dirty || echo dev)"

image:
	docker buildx build --platform $(PLATFORM) $(VERSION_ARG) --load -f deploy/Dockerfile -t magellanica-photos:latest .

ml-image:
	docker buildx build --platform $(PLATFORM) --load -f deploy/Dockerfile.ml -t magellanica-photos-ml:latest .

release:
	scripts/release.sh "$(VERSION)"

bench:
	docker build -f deploy/Dockerfile -t magellanica-photos:latest .
	mkdir -p "$(BENCH_OUT)"
	docker run --rm --user "$$(id -u):$$(id -g)" -v "$(CURDIR)/samples:/in:ro" -v "$(abspath $(BENCH_OUT)):/out" \
		magellanica-photos:latest imgbench -in /in -out /out

# Lightroom runs Lua 5.1. The plugin is tested with a stand-in for its SDK.
lightroom-test:
	docker run --rm -v "$(CURDIR)/lightroom:/lightroom:ro" alpine:3 sh -c 'apk add -q --no-cache lua5.1 && lua5.1 /lightroom/test/test.lua'

fixtures:
	docker build --target fixtures -f deploy/Dockerfile -t magellanica-photos-fixtures .
	docker run --rm -v "$(CURDIR)/backend/internal/media/testdata:/src/backend/internal/media/testdata" \
		-u "$$(id -u):$$(id -g)" magellanica-photos-fixtures

api-types:
	cd frontend && pnpm gen:api

sqlc:
	docker run --rm -u "$$(id -u):$$(id -g)" -v "$(CURDIR)/backend:/src" -w /src sqlc/sqlc:1.31.1 generate
