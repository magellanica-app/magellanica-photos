package places

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gone/"+regionsFile {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(r.URL.Path))
	}))
	defer server.Close()

	dir := t.TempDir()
	if err := Download(context.Background(), server.Client(), server.URL+"/", dir, func(string) {}); err != nil {
		t.Fatal(err)
	}
	for _, name := range Files {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != "/"+name {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}
	if err := Download(context.Background(), server.Client(), server.URL+"/gone/", dir, func(string) {}); err == nil {
		t.Error("a missing file downloaded")
	}
}
