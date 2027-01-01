// Package servertls holds the certificate the application serves HTTPS with: one given in files,
// or a self-signed one that it makes once. A paired phone remembers a certificate the system does
// not trust by its fingerprint, so the certificate must not change by itself.
package servertls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// generatedName holds the key and the certificate together, so that one rename stores both.
	generatedName = "server.pem"
	lifetime      = 10 * 365 * 24 * time.Hour
	// recheck is how often the files are looked at, however many connections arrive.
	recheck = 10 * time.Second
)

// Certificate is the server's certificate, read again when its files change.
type Certificate struct {
	certFile, keyFile string

	mu      sync.Mutex
	current *tls.Certificate
	stamp   string
	checked time.Time
}

// Load reads a certificate and its key from PEM files.
func Load(certFile, keyFile string) (*Certificate, error) {
	c := &Certificate{certFile: certFile, keyFile: keyFile, checked: time.Now()}
	stamp, err := c.fileStamp()
	if err != nil {
		return nil, fmt.Errorf("certificate: %w", err)
	}
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("certificate %s with key %s: %w", certFile, keyFile, err)
	}
	c.current, c.stamp = &pair, stamp
	return c, nil
}

// LoadOrCreate reads the certificate kept in dir, making one first when the folder holds none. A
// certificate that is there but cannot be read is an error: a new one in its place would be
// refused by every paired phone.
func LoadOrCreate(dir string) (*Certificate, error) {
	path := filepath.Join(dir, generatedName)
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := create(dir, path); err != nil {
			return nil, fmt.Errorf("make a certificate in %s: %w", dir, err)
		}
		slog.Info("made a self-signed certificate", "file", path)
	} else if err != nil {
		return nil, fmt.Errorf("certificate: %w", err)
	}
	return Load(path, path)
}

func create(dir, path string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}
	now := time.Now()
	// The server does not know the addresses it is reached by, and the apps take a certificate
	// with a known fingerprint for any of them.
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Magellanica Photos"},
		DNSNames:              []string{"localhost"},
		NotBefore:             now.Add(-24 * time.Hour),
		NotAfter:              now.Add(lifetime),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	data = append(data, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)

	// CreateTemp makes the file readable by its owner alone.
	tmp, err := os.CreateTemp(dir, generatedName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// fileStamp changes when either file is replaced or written.
func (c *Certificate) fileStamp() (string, error) {
	stamp := ""
	for _, name := range []string{c.certFile, c.keyFile} {
		info, err := os.Stat(name)
		if err != nil {
			return "", err
		}
		stamp += fmt.Sprintf("%d %d;", info.ModTime().UnixNano(), info.Size())
	}
	return stamp, nil
}

// reload takes changed files. While they cannot be read, such as halfway through being written,
// the certificate already loaded stays.
func (c *Certificate) reload() {
	stamp, err := c.fileStamp()
	if err == nil && stamp == c.stamp {
		return
	}
	var pair tls.Certificate
	if err == nil {
		pair, err = tls.LoadX509KeyPair(c.certFile, c.keyFile)
	}
	if err != nil {
		slog.Warn("kept the old certificate, as the new one cannot be read", "error", err)
		return
	}
	c.current, c.stamp = &pair, stamp
	slog.Info("loaded a changed certificate; phones that trusted a self-signed one by its fingerprint will ask again")
}

func (c *Certificate) get() *tls.Certificate {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.checked) >= recheck {
		c.checked = time.Now()
		c.reload()
	}
	return c.current
}

// Fingerprint is the SHA-256 of the certificate being served, in lower-case hex, as the apps
// compute it.
func (c *Certificate) Fingerprint() string {
	sum := sha256.Sum256(c.get().Certificate[0])
	return hex.EncodeToString(sum[:])
}

// KeyPin is the SHA-256 of the public key being served, as curl's --pinnedpubkey takes it. It stays
// the same when a certificate is renewed with the same key.
func (c *Certificate) KeyPin() string {
	sum := sha256.Sum256(c.get().Leaf.RawSubjectPublicKeyInfo)
	return "sha256//" + base64.StdEncoding.EncodeToString(sum[:])
}

// Config serves this certificate under every name.
func (c *Certificate) Config() *tls.Config {
	return &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return c.get(), nil },
	}
}
