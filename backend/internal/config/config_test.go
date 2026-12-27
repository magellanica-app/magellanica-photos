package config

import (
	"strings"
	"testing"
)

func setenv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, name := range []string{"PUBLIC_URL", "SESSION_SECRET", "TOTP_KEY", "CLEAN_CACHE_MAX", "CLEAN_MIN_FREE", "CLIENT_IP_HEADER"} {
		t.Setenv(name, "")
	}
	for n := 1; n <= maxOIDCProviders; n++ {
		for _, name := range []string{"NAME", "ISSUER", "CLIENT_ID", "CLIENT_SECRET"} {
			t.Setenv("OIDC_"+string(rune('0'+n))+"_"+name, "")
		}
	}
	t.Setenv("DATABASE_URL", "postgres://x")
	for name, value := range env {
		t.Setenv(name, value)
	}
}

func TestLoadOIDC(t *testing.T) {
	secret := strings.Repeat("s", 32)
	setenv(t, map[string]string{
		"PUBLIC_URL": "https://photos.example.org/", "SESSION_SECRET": secret,
		"OIDC_1_ISSUER": "https://accounts.google.com", "OIDC_1_CLIENT_ID": "id1", "OIDC_1_CLIENT_SECRET": "sec1", "OIDC_1_NAME": "Google",
		"OIDC_3_ISSUER": "https://auth.example.org", "OIDC_3_CLIENT_ID": "id3", "OIDC_3_CLIENT_SECRET": "sec3",
	})
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicURL != "https://photos.example.org" {
		t.Errorf("PublicURL = %q, want the trailing slash removed", cfg.PublicURL)
	}
	if len(cfg.OIDC) != 2 || cfg.OIDC[0].ID != "1" || cfg.OIDC[0].Name != "Google" || cfg.OIDC[1].ID != "3" || cfg.OIDC[1].Name != "Single sign-on" {
		t.Errorf("providers = %+v", cfg.OIDC)
	}
}

func TestLoadOIDCNeedsItsSettings(t *testing.T) {
	provider := map[string]string{"OIDC_1_ISSUER": "https://auth.example.org", "OIDC_1_CLIENT_ID": "id", "OIDC_1_CLIENT_SECRET": "sec"}
	with := func(extra map[string]string) map[string]string {
		env := map[string]string{}
		for k, v := range provider {
			env[k] = v
		}
		for k, v := range extra {
			env[k] = v
		}
		return env
	}
	secret := strings.Repeat("s", 32)
	for name, tt := range map[string]struct {
		env  map[string]string
		want string
	}{
		"no public address":            {with(map[string]string{"SESSION_SECRET": secret}), "PUBLIC_URL"},
		"a public address with a path": {with(map[string]string{"PUBLIC_URL": "https://x.org/photos", "SESSION_SECRET": secret}), "PUBLIC_URL"},
		"no scheme":                    {with(map[string]string{"PUBLIC_URL": "photos.example.org", "SESSION_SECRET": secret}), "PUBLIC_URL"},
		"a short secret":               {with(map[string]string{"PUBLIC_URL": "https://x.org", "SESSION_SECRET": "short"}), "SESSION_SECRET"},
		"no client secret":             {with(map[string]string{"PUBLIC_URL": "https://x.org", "SESSION_SECRET": secret, "OIDC_1_CLIENT_SECRET": ""}), "OIDC_1_CLIENT_SECRET"},
		"a client with no issuer":      {map[string]string{"OIDC_2_CLIENT_ID": "id", "PUBLIC_URL": "https://x.org", "SESSION_SECRET": secret}, "OIDC_2_ISSUER"},
	} {
		t.Run(name, func(t *testing.T) {
			setenv(t, tt.env)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one that names %s", err, tt.want)
			}
		})
	}

	// Without providers neither is needed.
	setenv(t, nil)
	if _, err := Load(); err != nil {
		t.Errorf("no providers: %v", err)
	}
}

func TestLoadTOTPKey(t *testing.T) {
	setenv(t, map[string]string{"TOTP_KEY": strings.Repeat("k", 32)})
	if cfg, err := Load(); err != nil || cfg.TOTPKey != strings.Repeat("k", 32) {
		t.Errorf("key = %q, error = %v", cfg.TOTPKey, err)
	}
	setenv(t, map[string]string{"TOTP_KEY": "short"})
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "TOTP_KEY") {
		t.Errorf("error = %v, want one that names TOTP_KEY", err)
	}
	// Without it two-factor sign-in is off, which is not an error.
	setenv(t, nil)
	if cfg, err := Load(); err != nil || cfg.TOTPKey != "" {
		t.Errorf("no key: %q, %v", cfg.TOTPKey, err)
	}
}

func TestLoadCleanLimits(t *testing.T) {
	setenv(t, nil)
	if cfg, err := Load(); err != nil || cfg.CleanCacheMax != 0 || cfg.CleanMinFree != 0 {
		t.Errorf("defaults: %d, %d, %v", cfg.CleanCacheMax, cfg.CleanMinFree, err)
	}
	setenv(t, map[string]string{"CLEAN_CACHE_MAX": "500M", "CLEAN_MIN_FREE": "1048576"})
	if cfg, err := Load(); err != nil || cfg.CleanCacheMax != 500<<20 || cfg.CleanMinFree != 1<<20 {
		t.Errorf("set: %d, %d, %v", cfg.CleanCacheMax, cfg.CleanMinFree, err)
	}
	setenv(t, map[string]string{"CLEAN_CACHE_MAX": "20g"})
	if cfg, err := Load(); err != nil || cfg.CleanCacheMax != 20<<30 {
		t.Errorf("lower case: %d, %v", cfg.CleanCacheMax, err)
	}
	for _, bad := range []string{"lots", "-1G", "0", "1.5G", "G"} {
		setenv(t, map[string]string{"CLEAN_MIN_FREE": bad})
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "CLEAN_MIN_FREE") {
			t.Errorf("%q: error = %v, want one that names CLEAN_MIN_FREE", bad, err)
		}
	}
}

func TestLoadClientIPHeader(t *testing.T) {
	setenv(t, map[string]string{"CLIENT_IP_HEADER": " CF-Connecting-IP "})
	if cfg, err := Load(); err != nil || cfg.ClientIPHeader != "CF-Connecting-IP" {
		t.Errorf("header = %q, error = %v", cfg.ClientIPHeader, err)
	}
	setenv(t, map[string]string{"CLIENT_IP_HEADER": "X-Real-IP, CF-Connecting-IP"})
	if _, err := Load(); err == nil {
		t.Error("two headers are accepted")
	}
}

func TestLoadMaxMegapixels(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/photos")
	for value, want := range map[string]int{"": 250, "50": 50, "1000": 1000} {
		t.Setenv("MAX_MEGAPIXELS", value)
		cfg, err := Load()
		if err != nil || cfg.MaxMegapixels != want {
			t.Errorf("MAX_MEGAPIXELS=%q: %d, %v, want %d", value, cfg.MaxMegapixels, err, want)
		}
	}
	for _, value := range []string{"0", "-1", "1001", "50MP"} {
		t.Setenv("MAX_MEGAPIXELS", value)
		if _, err := Load(); err == nil {
			t.Errorf("MAX_MEGAPIXELS=%q is accepted", value)
		}
	}
}

func TestLoadHTTPS(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	for _, c := range []struct {
		addr, cert, key, dir string
		ok                   bool
	}{
		{ok: true},
		{addr: ":8443", dir: "/data/tls", ok: true},
		{addr: ":8443", cert: "c", key: "k", ok: true},
		{addr: ":8443"},
		{addr: ":8443", cert: "c", dir: "/data/tls"},
	} {
		t.Setenv("HTTPS_ADDR", c.addr)
		t.Setenv("TLS_CERT_FILE", c.cert)
		t.Setenv("TLS_KEY_FILE", c.key)
		t.Setenv("TLS_DIR", c.dir)
		if _, err := Load(); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestLoadRefusesExampleSecrets(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"database password", map[string]string{"DATABASE_URL": "postgres://magellanica:change-me-app@postgres:5432/photos"}, "Database role"},
		{"database password in other case", map[string]string{"DATABASE_URL": "postgres://magellanica:Change-Me@postgres:5432/photos"}, "Database role"},
		{"database password as the guide writes it", map[string]string{"DATABASE_URL": "postgres://magellanica:<change-me-app>@postgres:5432/photos"}, "Database role"},
		{"media token", map[string]string{"MEDIA_TOKEN": "change-me-media-token"}, "MEDIA_TOKEN"},
		{"media token as the guide writes it", map[string]string{"MEDIA_TOKEN": "<change-me-media-token>"}, "MEDIA_TOKEN"},
		{"transcoder token", map[string]string{"TRANSCODER_URL": "http://t:1", "TRANSCODER_TOKEN": "change-me"}, "TRANSCODER_TOKEN"},
		{"ml token", map[string]string{"ML_TOKEN": "change-me"}, "ML_TOKEN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setenv(t, map[string]string{"MEDIA_TOKEN": "", "TRANSCODER_URL": "", "TRANSCODER_TOKEN": "", "ML_TOKEN": ""})
			for name, value := range tt.env {
				t.Setenv(name, value)
			}
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Load() error = %v, want one naming %q", err, tt.want)
			}
		})
	}

	setenv(t, map[string]string{"DATABASE_URL": "postgres://magellanica:s3cretOfMyOwn@postgres:5432/photos", "MEDIA_TOKEN": "", "TRANSCODER_TOKEN": "", "ML_TOKEN": "a-token-of-my-own"})
	if _, err := Load(); err != nil {
		t.Errorf("Load() with passwords of one's own = %v", err)
	}
}

func TestPlainHTTPLinks(t *testing.T) {
	tests := []struct {
		ml, transcoder string
		want           []string
	}{
		{"http://mac.local:8090", "", []string{"ML_URL"}},
		{"http://192.168.1.5:8090", "http://10.0.0.2:1", []string{"ML_URL", "TRANSCODER_URL"}},
		{"https://ml.example.com", "", nil},
		{"http://127.0.0.1:8090", "http://localhost:1", nil},
		{"http://[::1]:8090", "http://transcoder:8000", nil},
		{"", "", nil},
	}
	for _, tt := range tests {
		got := Config{MLURL: tt.ml, TranscoderURL: tt.transcoder}.PlainHTTPLinks()
		if strings.Join(got, ",") != strings.Join(tt.want, ",") {
			t.Errorf("PlainHTTPLinks(%q, %q) = %v, want %v", tt.ml, tt.transcoder, got, tt.want)
		}
	}
}

func TestOpenMLLink(t *testing.T) {
	for _, tt := range []struct {
		url, token string
		open       bool
	}{
		{"", "", false},
		{"http://ml:8090", "", false},
		{"http://127.0.0.1:8090", "", false},
		{"http://mac.local:8090", "", true},
		{"https://192.168.1.5:8090", "", true},
		{"http://mac.local:8090", "token", false},
	} {
		if got := (Config{MLURL: tt.url, MLToken: tt.token}).OpenMLLink(); got != tt.open {
			t.Errorf("OpenMLLink(%q, %q) = %v", tt.url, tt.token, got)
		}
	}
}
