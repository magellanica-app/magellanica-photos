package servertls

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadOrCreate(t *testing.T) {
	dir := t.TempDir()
	first, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, generatedName))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}

	// A restart serves the same certificate.
	again, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first.Fingerprint() != again.Fingerprint() {
		t.Error("the certificate changed between starts")
	}

	// What a client is served is what the fingerprint names.
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = again.Config()
	server.StartTLS()
	defer server.Close()
	conn, err := tls.Dial("tcp", server.Listener.Addr().String(), &tls.Config{InsecureSkipVerify: true, ServerName: "nas.local"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sum := sha256.Sum256(conn.ConnectionState().PeerCertificates[0].Raw)
	if got := hex.EncodeToString(sum[:]); got != again.Fingerprint() {
		t.Errorf("served %s, named %s", got, again.Fingerprint())
	}
	sum = sha256.Sum256(conn.ConnectionState().PeerCertificates[0].RawSubjectPublicKeyInfo)
	if got := "sha256//" + base64.StdEncoding.EncodeToString(sum[:]); got != again.KeyPin() {
		t.Errorf("served the key %s, named %s", got, again.KeyPin())
	}
}

func TestDamagedCertificateIsNotReplaced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, generatedName)
	if err := os.WriteFile(path, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(dir); err == nil {
		t.Fatal("no error")
	}
	if data, _ := os.ReadFile(path); string(data) != "damaged" {
		t.Error("the file was rewritten")
	}
}

func TestReload(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	c, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	next, err := LoadOrCreate(other)
	if err != nil {
		t.Fatal(err)
	}
	old := c.Fingerprint()
	path := filepath.Join(dir, generatedName)
	write := func(data []byte) {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		c.checked = time.Time{}
	}

	write([]byte("half a file"))
	if c.Fingerprint() != old {
		t.Error("a file that cannot be read replaced the certificate")
	}
	data, err := os.ReadFile(filepath.Join(other, generatedName))
	if err != nil {
		t.Fatal(err)
	}
	write(data)
	if c.Fingerprint() != next.Fingerprint() {
		t.Error("the new certificate was not loaded")
	}
}
