// Package config reads application settings from the environment.
package config

import (
	"errors"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// DefaultHTTPAddr is where the server listens without HTTP_ADDR.
const DefaultHTTPAddr = ":8080"

// Config holds the application settings.
type Config struct {
	// DemoMode is the public demo: sign-in settings are fixed, sharing is off and accounts are limited.
	DemoMode bool
	// DemoReviewer is the login of the one demo account that may also use a password, for an
	// app store review.
	DemoReviewer string
	// ResumableUploads lets a phone send a file in pieces.
	ResumableUploads         bool
	ActivityMaintenanceToken string
	HTTPAddr                 string
	// HTTPSAddr turns on HTTPS served by the application itself, next to HTTP. Its certificate
	// comes from TLSCertFile and TLSKeyFile, or is made once and kept in TLSDir.
	HTTPSAddr    string
	TLSCertFile  string
	TLSKeyFile   string
	TLSDir       string
	DatabaseURL  string
	LibraryDir   string
	CacheDir     string
	FoldersDir   string
	ImportDir    string
	ImportStable time.Duration
	// MaxMegapixels is the largest picture that is decoded.
	MaxMegapixels int
	Workers       int
	CookieSecure  bool
	// ClientIPHeader names the header in which a trusted proxy gives the client's address, such as
	// CF-Connecting-IP. Empty when the application must not believe any such header.
	ClientIPHeader string
	LogLevel       slog.Level
	// LogFormat is "text" or "json".
	LogFormat string
	// MLURL is the address of the ML service. Without it ML is off.
	MLURL   string
	MLToken string
	// MLModel is the model whose vectors the application uses, as the service
	// names it, with the version of its preprocessing.
	MLModel string
	// TranscoderURL is the address of the transcoder, which makes H.264
	// copies of videos on the graphics. Without it no copies are made.
	TranscoderURL   string
	TranscoderToken string
	// MediaSocket is where the replicas of the media service connect, which then read the pictures
	// and videos. Without it the application reads them itself.
	MediaSocket string
	MediaToken  string
	// LibraryReadOnlyDir, CacheReadOnlyDir and FoldersReadOnlyDir are read-only mounts of the library,
	// the cache and the library folders, from which the files given to the media service are opened.
	// The last may be the folders mount itself while that is read-only.
	LibraryReadOnlyDir string
	CacheReadOnlyDir   string
	FoldersReadOnlyDir string
	// CleanCacheMax bounds the space the versions of videos without metadata take in the cache, and
	// CleanMinFree is the free space they leave on its disk. Zero means the defaults.
	CleanCacheMax, CleanMinFree int64
	// DiskReserve is the least free space kept on every volume, whatever the settings say.
	DiskReserve int64
	// PublicURL is the address people open the application at, such as https://photos.example.org.
	// Redirect addresses for sign-in through a provider are built from it, never from request headers.
	PublicURL string
	// SessionSecret signs the short-lived cookie that carries a sign-in through a provider.
	SessionSecret string
	// OIDC lists the providers people may sign in with.
	OIDC []OIDCProvider
	// TOTPKey encrypts the secrets of two-factor sign-in. Without it two-factor sign-in cannot be turned on.
	TOTPKey string
}

// OIDCProvider is one OpenID Connect provider, set by OIDC_<n>_* variables with n from 1.
type OIDCProvider struct {
	// ID is n, the provider's number, which appears in the redirect address.
	ID           string
	Name         string
	Issuer       string
	ClientID     string
	ClientSecret string
}

const maxOIDCProviders = 9

// Load reads the settings from the environment.
func Load() (Config, error) {
	cfg := Config{
		DemoMode:                 os.Getenv("DEMO_MODE") == "true",
		DemoReviewer:             strings.TrimSpace(os.Getenv("DEMO_REVIEWER")),
		ResumableUploads:         os.Getenv("RESUMABLE_UPLOADS") != "false",
		ActivityMaintenanceToken: os.Getenv("ACTIVITY_MAINTENANCE_TOKEN"),
		HTTPAddr:                 getenv("HTTP_ADDR", DefaultHTTPAddr),
		HTTPSAddr:                os.Getenv("HTTPS_ADDR"),
		TLSCertFile:              os.Getenv("TLS_CERT_FILE"),
		TLSKeyFile:               os.Getenv("TLS_KEY_FILE"),
		TLSDir:                   os.Getenv("TLS_DIR"),
		DatabaseURL:              os.Getenv("DATABASE_URL"),
		LibraryDir:               getenv("LIBRARY_DIR", "/data/library"),
		CacheDir:                 getenv("CACHE_DIR", "/data/cache"),
		FoldersDir:               getenv("FOLDERS_DIR", "/data/folders"),
		ImportDir:                getenv("IMPORT_DIR", "/data/import"),
		CookieSecure:             os.Getenv("COOKIE_INSECURE") != "true",
		ClientIPHeader:           strings.TrimSpace(os.Getenv("CLIENT_IP_HEADER")),
		MLURL:                    os.Getenv("ML_URL"),
		MLToken:                  os.Getenv("ML_TOKEN"),
		MLModel:                  getenv("ML_MODEL", "google/siglip2-base-patch16-384@1"),
		TranscoderURL:            os.Getenv("TRANSCODER_URL"),
		TranscoderToken:          os.Getenv("TRANSCODER_TOKEN"),
		MediaSocket:              os.Getenv("MEDIA_SOCKET"),
		MediaToken:               os.Getenv("MEDIA_TOKEN"),
		LibraryReadOnlyDir:       os.Getenv("LIBRARY_RO_DIR"),
		CacheReadOnlyDir:         os.Getenv("CACHE_RO_DIR"),
		FoldersReadOnlyDir:       getenv("FOLDERS_RO_DIR", getenv("FOLDERS_DIR", "/data/folders")),
	}
	if cfg.MediaSocket != "" && (len(cfg.MediaToken) < 16 || cfg.LibraryReadOnlyDir == "" || cfg.CacheReadOnlyDir == "") {
		return Config{}, errors.New("MEDIA_SOCKET needs MEDIA_TOKEN of at least 16 characters, LIBRARY_RO_DIR and CACHE_RO_DIR")
	}
	if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
		return Config{}, errors.New("TLS_CERT_FILE and TLS_KEY_FILE are set together or not at all")
	}
	// TLS_DIR has no default: a certificate in the container's own files would change with every
	// new container, and paired phones would refuse it.
	if cfg.HTTPSAddr != "" && cfg.TLSCertFile == "" && cfg.TLSDir == "" {
		return Config{}, errors.New("HTTPS_ADDR needs TLS_CERT_FILE and TLS_KEY_FILE, or TLS_DIR to keep a certificate in")
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if err := refuseExampleSecrets(cfg); err != nil {
		return Config{}, err
	}
	if cfg.TranscoderURL != "" && cfg.TranscoderToken == "" {
		return Config{}, errors.New("TRANSCODER_TOKEN is required with TRANSCODER_URL")
	}
	if strings.ContainsAny(cfg.ClientIPHeader, " \t,:") {
		return Config{}, errors.New("CLIENT_IP_HEADER must be the name of one header, such as CF-Connecting-IP")
	}
	cfg.PublicURL = strings.TrimRight(os.Getenv("PUBLIC_URL"), "/")
	cfg.SessionSecret = os.Getenv("SESSION_SECRET")
	cfg.TOTPKey = os.Getenv("TOTP_KEY")
	if cfg.TOTPKey != "" && len(cfg.TOTPKey) < 32 {
		return Config{}, errors.New("TOTP_KEY must be at least 32 characters, such as the output of: openssl rand -base64 32")
	}
	for n := 1; n <= maxOIDCProviders; n++ {
		prefix := "OIDC_" + strconv.Itoa(n) + "_"
		issuer := os.Getenv(prefix + "ISSUER")
		if issuer == "" {
			if os.Getenv(prefix+"CLIENT_ID") != "" {
				return Config{}, errors.New(prefix + "ISSUER is required with " + prefix + "CLIENT_ID")
			}
			continue
		}
		p := OIDCProvider{
			ID:           strconv.Itoa(n),
			Name:         getenv(prefix+"NAME", "Single sign-on"),
			Issuer:       issuer,
			ClientID:     os.Getenv(prefix + "CLIENT_ID"),
			ClientSecret: os.Getenv(prefix + "CLIENT_SECRET"),
		}
		if p.ClientID == "" || p.ClientSecret == "" {
			return Config{}, errors.New(prefix + "CLIENT_ID and " + prefix + "CLIENT_SECRET are required with " + prefix + "ISSUER")
		}
		cfg.OIDC = append(cfg.OIDC, p)
	}
	if len(cfg.OIDC) > 0 {
		if u, err := url.Parse(cfg.PublicURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" {
			return Config{}, errors.New("PUBLIC_URL is required with OIDC_1_ISSUER and must look like https://photos.example.org")
		}
		if len(cfg.SessionSecret) < 32 {
			return Config{}, errors.New("SESSION_SECRET of at least 32 characters is required with OIDC_1_ISSUER")
		}
	}
	var err error
	if cfg.CleanCacheMax, err = parseBytes("CLEAN_CACHE_MAX"); err != nil {
		return Config{}, err
	}
	if cfg.CleanMinFree, err = parseBytes("CLEAN_MIN_FREE"); err != nil {
		return Config{}, err
	}
	if cfg.DiskReserve, err = parseBytes("DISK_RESERVE"); err != nil {
		return Config{}, err
	}
	workers, err := strconv.Atoi(getenv("WORKERS", "3"))
	if err != nil || workers < 1 {
		return Config{}, errors.New("WORKERS must be a positive number")
	}
	cfg.Workers = workers
	cfg.MaxMegapixels, err = strconv.Atoi(getenv("MAX_MEGAPIXELS", "250"))
	if err != nil || cfg.MaxMegapixels < 1 || cfg.MaxMegapixels > 1000 {
		return Config{}, errors.New("MAX_MEGAPIXELS must be a number from 1 to 1000")
	}
	stable, err := strconv.Atoi(getenv("IMPORT_STABLE_SECONDS", "60"))
	if err != nil || stable < 0 {
		return Config{}, errors.New("IMPORT_STABLE_SECONDS must be zero or a positive number")
	}
	cfg.ImportStable = time.Duration(stable) * time.Second
	if err := cfg.LogLevel.UnmarshalText([]byte(getenv("LOG_LEVEL", "info"))); err != nil {
		return Config{}, errors.New("LOG_LEVEL must be debug, info, warn or error")
	}
	cfg.LogFormat = getenv("LOG_FORMAT", "text")
	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		return Config{}, errors.New("LOG_FORMAT must be text or json")
	}
	return cfg, nil
}

// parseBytes reads a size such as 500M, 20G or 1048576, in binary units; empty is zero.
func parseBytes(name string) (int64, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return 0, nil
	}
	shift := 0
	switch strings.ToUpper(value[len(value)-1:]) {
	case "K":
		shift = 10
	case "M":
		shift = 20
	case "G":
		shift = 30
	case "T":
		shift = 40
	}
	if shift > 0 {
		value = value[:len(value)-1]
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 || n > (1<<62)>>shift {
		return 0, errors.New(name + " must be a size such as 500M or 20G")
	}
	return n << shift, nil
}

func getenv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// exampleSecretMark is in every secret that the guide shows, as <change-me-app>, and in those of its older examples.
const exampleSecretMark = "change-me"

// refuseExampleSecrets stops the start with a password or token that is the example from the guide,
// which is public: whoever reads it knows it.
func refuseExampleSecrets(cfg Config) error {
	isExample := func(secret string) bool {
		return strings.Contains(strings.ToLower(secret), exampleSecretMark)
	}
	// The whole address, as an example such as postgres://magellanica:<change-me-app>@host is not a URL to parse.
	if isExample(cfg.DatabaseURL) {
		return errors.New("DATABASE_URL holds the example password from the guide: give the role of the application a password of its own. " +
			"On a database that exists, change it there as well, as described under \"Database role\" in docs/deployment.md")
	}
	for name, secret := range map[string]string{"MEDIA_TOKEN": cfg.MediaToken, "TRANSCODER_TOKEN": cfg.TranscoderToken, "ML_TOKEN": cfg.MLToken} {
		if isExample(secret) {
			return errors.New(name + " is the example from the guide: use one of your own, such as the output of: openssl rand -hex 32")
		}
	}
	return nil
}

// nearby tells whether host is this machine or a service in the same container network.
func nearby(host string) bool {
	ip, err := netip.ParseAddr(host)
	if err == nil {
		return ip.IsLoopback()
	}
	return host == "localhost" || !strings.Contains(host, ".")
}

// OpenMLLink tells whether the ML service is on another machine and is sent no token.
func (c Config) OpenMLLink() bool {
	u, err := url.Parse(c.MLURL)
	return err == nil && c.MLURL != "" && c.MLToken == "" && !nearby(u.Hostname())
}

// PlainHTTPLinks names the settings that send photos' previews, search words or a token to another
// machine over plain HTTP. Loopback and a single-word host, which is a service in the same
// container network, are left out.
func (c Config) PlainHTTPLinks() []string {
	var names []string
	for name, address := range map[string]string{"ML_URL": c.MLURL, "TRANSCODER_URL": c.TranscoderURL} {
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "http" {
			continue
		}
		if nearby(u.Hostname()) {
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
