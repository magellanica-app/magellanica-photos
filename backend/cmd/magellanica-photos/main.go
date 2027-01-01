// Command magellanica-photos runs the Magellanica Photos server.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/magellanica-app/magellanica-photos/backend/db"
	"github.com/magellanica-app/magellanica-photos/backend/internal/api"
	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/config"
	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
	"github.com/magellanica-app/magellanica-photos/backend/internal/export"
	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/library"
	"github.com/magellanica-app/magellanica-photos/backend/internal/ml"
	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/places"
	"github.com/magellanica-app/magellanica-photos/backend/internal/scan"
	"github.com/magellanica-app/magellanica-photos/backend/internal/servertls"
	"github.com/magellanica-app/magellanica-photos/backend/internal/similar"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
	"github.com/magellanica-app/magellanica-photos/backend/internal/transcode"
	"github.com/magellanica-app/magellanica-photos/backend/internal/transcoder"
	"github.com/magellanica-app/magellanica-photos/backend/internal/web"
	"github.com/magellanica-app/magellanica-photos/backend/internal/webdav"
)

const usage = `usage: magellanica-photos <command>

commands:
  serve                 apply pending migrations and start the server
  migrate               apply pending migrations and exit
  healthcheck           exit with 1 unless the server on this machine answers and has its database
  create-admin <login>  create an administrator, reading the password from stdin
  verify-originals      read every stored original and mark the damaged ones, to be
                        replaced by the next copy that is uploaded or imported
  export <dir> [login]  copy the photos of every user, or of one, into the folder under their
                        own names, by album, with their tags and descriptions
  render-grid           queue new grid previews of all photos with the current
                        settings; a running server makes them
  render-previews       queue new grid and viewer previews of all photos from
                        their originals, as after a restore
  load-places [dir]     download the GeoNames places (about 220 MB, CC BY 4.0), or read
                        them from dir, so that photos are named after their places
  db-role-sql           print the SQL that gives the application a database role
                        without SUPERUSER, to run with psql as the superuser`

// version is the build, set by the linker.
var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	if command == "db-role-sql" && len(args) == 1 {
		// It needs no settings and no database: its output goes to psql in the database's container.
		_, err := fmt.Print(db.AppRoleSQL)
		return err
	}
	if command == "healthcheck" && len(args) == 1 {
		// It asks the running server, so it needs no database and runs no migrations.
		return healthcheck(os.Getenv("HTTP_ADDR"))
	}
	if (command == "media" || command == "media-task") && len(args) == 1 {
		// The media service has no database and none of the application's settings.
		if command == "media-task" {
			return parse.ServeTask()
		}
		return serveMedia()
	}
	switch {
	case command == "serve" && len(args) == 1:
	case command == "migrate" && len(args) == 1:
	case command == "create-admin" && len(args) == 2:
	case command == "verify-originals" && len(args) == 1:
	case command == "export" && (len(args) == 2 || len(args) == 3):
	case command == "render-grid" && len(args) == 1:
	case command == "render-previews" && len(args) == 1:
	case command == "load-places" && len(args) <= 2:
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	setupLogging(cfg)
	if command == "serve" {
		slog.Info("starting Magellanica Photos", "version", version)
	}
	for _, name := range cfg.PlainHTTPLinks() {
		slog.Warn("the link is plain HTTP: what goes over it, a token included, can be read on the way; keep it inside a network you trust, or use https", "setting", name)
	}

	if cfg.OpenMLLink() {
		slog.Warn("the ML service is on another machine and ML_TOKEN is empty: anyone on the network can use it; set the same token for both")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}

	switch command {
	case "serve":
		return serve(ctx, cfg, pool)
	case "create-admin":
		return createAdmin(ctx, pool, args[1])
	case "verify-originals":
		layout := storage.Layout{Library: cfg.LibraryDir}
		res, err := ingest.VerifyOriginals(ctx, store.New(pool), layout, func(line string) { fmt.Fprintln(os.Stderr, line) })
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Checked %d originals: %d damaged, %d missing, %d unreadable\n", res.Checked, res.Damaged, res.Missing, res.Unreadable)
	case "export":
		return exportLibrary(ctx, cfg, pool, args[1:])
	case "render-grid":
		count, err := jobs.QueueGridRenders(ctx, pool)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Queued new grid previews of %d photos\n", count)
	case "render-previews":
		count, err := jobs.QueuePreviewRenders(ctx, pool)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Queued new previews of %d photos\n", count)
		failed, err := jobs.RetryFailed(ctx, pool)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Queued %d failed photos again\n", failed)
	case "load-places":
		return loadPlaces(ctx, cfg, pool, args[1:])
	}
	return nil
}

// exportLibrary writes the libraries to the folder given, of the user given or of all.
func exportLibrary(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, args []string) error {
	reserve, err := (&disk.Monitor{Queries: store.New(pool), MinReserve: cfg.DiskReserve}).Reserve(ctx)
	if err != nil {
		return err
	}
	exporter := &export.Exporter{
		Pool:    pool,
		Layout:  storage.Layout{Library: cfg.LibraryDir, Cache: cfg.CacheDir, Folders: cfg.FoldersDir},
		Apart:   []string{cfg.ImportDir},
		Reserve: reserve,
		Report:  func(line string) { fmt.Fprintln(os.Stderr, line) },
	}
	login := ""
	if len(args) == 2 {
		login = args[1]
	}
	res, err := exporter.Run(ctx, args[0], login)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Exported %d files, %d names changed; %d photos of other users in albums left out\n", res.Photos, res.Renamed, res.Others)
	if res.Problems > 0 {
		return fmt.Errorf("%d originals are missing, cannot be read or are not as they were added; they are listed above", res.Problems)
	}
	return nil
}

// healthcheck asks the server that listens on addr, the value of HTTP_ADDR, whether it is well.
func healthcheck(addr string) error {
	if addr == "" {
		addr = config.DefaultHTTPAddr
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("HTTP_ADDR: %w", err)
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	// No proxy from the environment: the server is on this machine.
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/api/v1/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answers %s", resp.Status)
	}
	return nil
}

// loadPlaces fills the places from the files in the directory given, or from
// downloaded ones.
func loadPlaces(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, args []string) error {
	report := func(step string) { fmt.Fprintln(os.Stderr, step) }
	var count int
	var err error
	if len(args) == 1 {
		report("Loading the places, which takes a few minutes")
		count, err = places.Load(ctx, pool, args[0], api.Languages())
	} else {
		monitor := &disk.Monitor{Queries: store.New(pool), MinReserve: cfg.DiskReserve, Paths: map[string]string{disk.Cache: cfg.CacheDir}}
		fetcher := places.Fetcher{Pool: pool, CacheDir: cfg.CacheDir, Languages: api.Languages(), Disk: monitor}
		count, err = fetcher.Run(ctx, report)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Loaded %d places; a running server names the photos within a few minutes\n", count)
	return nil
}

func createAdmin(ctx context.Context, pool *pgxpool.Pool, login string) error {
	if err := auth.ValidateLogin(login); err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, "Password: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return fmt.Errorf("read password: %w", err)
	}
	password := strings.TrimRight(line, "\r\n")
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	_, err = store.New(pool).CreateUser(ctx, store.CreateUserParams{Login: login, PasswordHash: hash, Role: auth.RoleAdmin})
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Created administrator %s\n", login)
	return nil
}

func serve(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) error {
	layout := storage.Layout{Library: cfg.LibraryDir, Cache: cfg.CacheDir, Folders: cfg.FoldersDir}
	monitor := &disk.Monitor{Queries: store.New(pool), MinReserve: cfg.DiskReserve, Paths: map[string]string{
		disk.Library: cfg.LibraryDir, disk.Cache: cfg.CacheDir, disk.Import: cfg.ImportDir, disk.Folders: cfg.FoldersDir,
	}}
	if err := ingest.CheckLibrary(ctx, store.New(pool), layout); err != nil {
		return err
	}
	if err := layout.Ensure(); err != nil {
		return err
	}

	mediaSettings, err := store.New(pool).GetMediaSettings(ctx)
	if err != nil {
		return fmt.Errorf("read the media settings: %w", err)
	}
	parser, closeParser, err := newParser(cfg, layout, mediaSettings.Warm)
	if err != nil {
		return err
	}
	defer closeParser()

	copies := &transcode.Service{Queries: store.New(pool), Layout: layout, CleanMax: cfg.CleanCacheMax, CleanMinFree: cfg.CleanMinFree, Parser: parser, Disk: monitor}
	if cfg.TranscoderURL != "" {
		copies.Backend = transcoder.NewClient(cfg.TranscoderURL, cfg.TranscoderToken)
	}

	ingester := &ingest.Service{Pool: pool, Layout: layout, Disk: monitor}
	scanner := &scan.Service{Ingest: ingester, Dir: cfg.ImportDir, Stable: cfg.ImportStable}
	libraries := &library.Service{Ingest: ingester, Stable: cfg.ImportStable}
	var mlClient *ml.Client
	if cfg.MLURL != "" {
		mlClient = ml.NewClient(cfg.MLURL, cfg.MLToken)
	}
	embedder := &ml.Service{
		Disk:    monitor,
		Monitor: ml.NewMonitor(mlClient, cfg.MLModel),
		Client:  mlClient,
		Model:   cfg.MLModel,
		Layout:  layout,
		Queries: store.New(pool),
	}
	similarity := &similar.Service{Model: cfg.MLModel, Layout: layout, Pool: pool, Parser: parser, Disk: monitor}
	jobClient, err := jobs.NewClient(pool, jobs.Config{
		Layout:  layout,
		Parser:  parser,
		Workers: cfg.Workers,
		Disk:    monitor,
		Register: func(workers *river.Workers) {
			scanner.Register(workers)
			libraries.Register(workers)
			embedder.Register(workers)
			river.AddWorker(workers, &ml.FaceWorker{Client: mlClient, Monitor: embedder.Monitor, Pool: pool, Layout: layout, Disk: monitor})
			river.AddWorker(workers, &ml.RegroupWorker{Pool: pool})
			similarity.Register(workers)
			river.AddWorker(workers, &places.Worker{Pool: pool, Disk: monitor})
			river.AddWorker(workers, &places.LoadWorker{Fetcher: places.Fetcher{Pool: pool, CacheDir: layout.Cache, Languages: api.Languages(), Disk: monitor}})
			copies.Register(workers)
		},
		Queues: map[string]river.QueueConfig{
			ml.QueueML:           {MaxWorkers: 1},
			"people":             {MaxWorkers: 1},
			library.Queue:        {MaxWorkers: 1},
			transcode.Queue:      {MaxWorkers: 1},
			transcode.CleanQueue: {MaxWorkers: 1},
		},
		PeriodicJobs: []*river.PeriodicJob{
			ml.PeriodicJob(embedder.Monitor),
			ml.PeopleJob(embedder.Monitor),
			similar.PeriodicJob(),
			places.PeriodicJob(),
			transcode.PeriodicJob(),
			library.PeriodicJob(),
		},
		Processed: copies.Processed,
	})
	if err != nil {
		return fmt.Errorf("create job client: %w", err)
	}
	ingester.Jobs = jobClient
	copies.Jobs = jobClient
	embedder.Jobs = jobClient
	if err := ml.RegroupPending(ctx, pool, jobClient); err != nil {
		return fmt.Errorf("queue face regrouping: %w", err)
	}
	if err := jobClient.Start(ctx); err != nil {
		return fmt.Errorf("start jobs: %w", err)
	}
	defer func() {
		// Jobs stopped here run again on the next start.
		stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := jobClient.StopAndCancel(stopCtx); err != nil {
			slog.Error("stop jobs", "error", err)
		}
	}()

	// A run starts as soon as the service comes up, rather than within a minute.
	embedder.Monitor.OnAvailable(func() {
		if _, err := jobClient.Insert(ctx, ml.EmbedPhotosArgs{}, nil); err != nil {
			slog.Error("queue embedding", "error", err)
		}
	})
	go embedder.Monitor.Run(ctx)
	// Started once the jobs run, so that a transcoder found at once queues
	// the copies that wait for it.
	go copies.Run(ctx)

	static, err := web.Handler()
	if err != nil {
		return err
	}
	totpKey, err := auth.NewTOTPKey(cfg.TOTPKey)
	if err != nil {
		return err
	}
	if err := api.DisableUnreadableTwoFactor(ctx, store.New(pool), totpKey); err != nil {
		return err
	}
	// Only the media service has warm processes to switch.
	warmSwitch, _ := parser.(api.WarmSwitch)
	certificate, err := loadCertificate(cfg)
	if err != nil {
		return err
	}
	var fingerprint, keyPin func() string
	if certificate != nil {
		fingerprint, keyPin = certificate.Fingerprint, certificate.KeyPin
	}
	handler := api.NewHandler(api.Deps{
		DemoMode:                 cfg.DemoMode,
		DemoReviewer:             cfg.DemoReviewer,
		ResumableUploads:         cfg.ResumableUploads,
		ActivityMaintenanceToken: cfg.ActivityMaintenanceToken,
		DB:                       pool,
		Pool:                     pool,
		Queries:                  store.New(pool),
		Ingest:                   ingester,
		Scan:                     scanner,
		Library:                  libraries,
		Disk:                     monitor,
		Layout:                   layout,
		Parser:                   parser,
		Warm:                     warmSwitch,
		ML:                       embedder,
		Transcode:                copies,
		CookieSecure:             cfg.CookieSecure,
		ClientIPHeader:           cfg.ClientIPHeader,
		PublicURL:                cfg.PublicURL,
		Fingerprint:              fingerprint,
		KeyPin:                   keyPin,
		SessionSecret:            cfg.SessionSecret,
		OIDCProviders:            cfg.OIDC,
		TOTP:                     totpKey,
		WebDAV:                   &webdav.Handler{Queries: store.New(pool), Ingest: ingester, Layout: layout},
		Static:                   static,
	})
	servers := []*http.Server{newServer(ctx, cfg.HTTPAddr, handler)}
	if certificate != nil {
		secure := newServer(ctx, cfg.HTTPSAddr, direct(handler, cfg.ClientIPHeader))
		secure.TLSConfig = certificate.Config()
		servers = append(servers, secure)
		slog.Info("serving HTTPS", "addr", cfg.HTTPSAddr, "sha256", certificate.Fingerprint())
	}
	return listen(ctx, servers...)
}

// loadCertificate returns the certificate for HTTPS, or nil while HTTPS is off.
func loadCertificate(cfg config.Config) (*servertls.Certificate, error) {
	switch {
	case cfg.HTTPSAddr == "":
		return nil, nil
	case cfg.TLSCertFile != "":
		return servertls.Load(cfg.TLSCertFile, cfg.TLSKeyFile)
	default:
		return servertls.LoadOrCreate(cfg.TLSDir)
	}
}

// direct serves the listener that clients reach without a proxy: the header in which a proxy
// gives a client's address would there be whatever the client wrote.
func direct(next http.Handler, clientIPHeader string) http.Handler {
	if clientIPHeader == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del(clientIPHeader)
		next.ServeHTTP(w, r)
	})
}

// newParser returns what reads pictures and videos: the replicas of the media service where it is
// set up, and this process otherwise.
func newParser(cfg config.Config, layout storage.Layout, warm bool) (parse.Parser, func(), error) {
	if cfg.MediaSocket == "" {
		local, err := parse.NewLocal(parse.Options{ScratchDir: layout.ScratchDir(), MaxMegapixels: cfg.MaxMegapixels})
		if err != nil {
			return nil, nil, err
		}
		slog.Warn("pictures and videos are read by the application itself, without isolation: a file made to " +
			"exploit a media library could reach the database, the originals and the network. See \"Media service\" " +
			"in docs/deployment.md")
		return local, local.Close, nil
	}
	// Large temporary files, as of an upload, go to the disk of the cache.
	if os.Getenv("TMPDIR") == "" {
		if err := os.Setenv("TMPDIR", layout.ScratchDir()); err != nil {
			return nil, nil, err
		}
	}
	remote, err := parse.Listen(parse.RemoteOptions{
		Socket: cfg.MediaSocket,
		Token:  cfg.MediaToken,
		Warm:   warm,
		Mounts: []parse.Mount{
			{Dir: layout.Library, ReadOnly: cfg.LibraryReadOnlyDir},
			{Dir: layout.Cache, ReadOnly: cfg.CacheReadOnlyDir},
			{Dir: layout.Folders, ReadOnly: cfg.FoldersReadOnlyDir},
		},
		MaxMegapixels:   cfg.MaxMegapixels,
		RequireReadOnly: true,
	})
	if err != nil {
		return nil, nil, err
	}
	slog.Info("pictures and videos are read by the media service", "socket", cfg.MediaSocket)
	return remote, remote.Close, nil
}

// serveMedia runs one replica of the media service.
func serveMedia() error {
	socket, token := os.Getenv("MEDIA_SOCKET"), os.Getenv("MEDIA_TOKEN")
	if socket == "" || len(token) < 16 {
		return errors.New("the media service needs MEDIA_SOCKET and MEDIA_TOKEN of at least 16 characters")
	}
	scratch := os.Getenv("TMPDIR")
	if scratch == "" {
		scratch = "/var/tmp"
	}
	clean, err := parse.Sandbox(scratch)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	replica := &parse.Replica{
		Socket: socket, Token: token, Scratch: scratch, Clean: clean,
		Command: func() *exec.Cmd { return exec.Command(self, "media-task") },
	}
	// Started only while the application asks for them.
	const share = "/usr/local/share/magellanica-photos/"
	replica.Warm = &parse.Warm{
		EXIF: []string{"perl", share + "warm-exif.pl", share + "warm.jpg"},
		JPEG: []string{"magellanica-warm-jpeg"},
	}
	slog.Info("media service ready", "socket", socket, "version", version)
	return replica.Run(ctx)
}

func newServer(ctx context.Context, addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// Longer than proxies keep idle connections, 2 minutes for Caddy and 90 seconds for
		// cloudflared, so that none sends a request on a connection being closed. Bodies have
		// limits of their own in api.NewHandler.
		IdleTimeout: 3 * time.Minute,
		// Ends long-lived event streams on shutdown.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
}

// listen runs the servers until ctx ends or one of them fails. A server with a TLSConfig serves
// HTTPS.
func listen(ctx context.Context, servers ...*http.Server) error {
	errc := make(chan error, len(servers))
	for _, srv := range servers {
		go func() {
			slog.Info("listening", "addr", srv.Addr)
			if srv.TLSConfig != nil {
				errc <- srv.ListenAndServeTLS("", "")
			} else {
				errc <- srv.ListenAndServe()
			}
		}()
	}

	var failure error
	select {
	case failure = <-errc:
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, srv := range servers {
		if err := srv.Shutdown(shutdownCtx); err != nil && failure == nil {
			failure = err
		}
	}
	if errors.Is(failure, http.ErrServerClosed) {
		return nil
	}
	return failure
}

// setupLogging writes logs to stderr, where Docker collects them.
func setupLogging(cfg config.Config) {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var handler slog.Handler = slog.NewTextHandler(os.Stderr, opts)
	if cfg.LogFormat == "json" {
		handler = slog.NewJSONHandler(os.Stderr, opts)
	}
	slog.SetDefault(slog.New(handler))
}
