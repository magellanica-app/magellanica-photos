// Package placestest writes a small set of GeoNames files for tests.
package placestest

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The places of the files.
const (
	Moscow        = 524901
	Annino        = 2000001
	SaintPeter    = 498817
	russianMoscow = "Москва"
)

func line(fields ...string) string { return strings.Join(fields, "\t") + "\n" }

func city(id, name, lat, lon, feature, population string) string {
	region := "48"
	if name == "Saint Petersburg" {
		region = "66"
	}
	return line(id, name, name, "", lat, lon, "P", feature, "RU", "", region, "", "", "", population)
}

// name is a line of the alternate names: flags are preferred, short,
// colloquial and historic.
func name(place, language, value string, flags ...string) string {
	return line(append([]string{"1", place, language, value}, flags...)...)
}

// Dir writes the files and returns their directory.
func Dir(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "cities1000.zip"), "cities1000.txt",
		city("524901", "Moscow", "55.75222", "37.61556", "PPLC", "10381222")+
			city("2000001", "Annino", "55.5835", "37.5980", "PPLX", "150000")+
			city("498817", "Saint Petersburg", "59.93863", "30.31413", "PPLA", "5351935")+
			city("2000002", "Gone", "55.75300", "37.61600", "PPLQ", "10"))
	regions := line("RU.48", "Moscow", "Moscow", "524894") + line("RU.66", "St.-Petersburg", "St.-Petersburg", "536203")
	if err := os.WriteFile(filepath.Join(dir, "admin1CodesASCII.txt"), []byte(regions), 0o600); err != nil {
		t.Fatal(err)
	}
	writeZip(t, filepath.Join(dir, "alternateNamesV2.zip"), "alternateNamesV2.txt",
		name("524901", "ru", russianMoscow, "1")+
			name("524901", "ru", "Третий Рим", "", "", "1")+
			name("524894", "ru", russianMoscow)+
			name("2000001", "ru", "Аннино")+
			name("498817", "ru", "Санкт-Петербург", "1")+
			name("498817", "ru", "Ленинград", "", "", "", "1")+
			name("498817", "ru", "Петроград", "", "", "", "1")+
			name("536203", "ru", "Санкт-Петербург")+
			name("524901", "zh-Hant", "莫斯科 (繁)", "1")+
			name("524901", "zh-CN", "莫斯科")+
			name("524901", "pt", "Moscovo", "1")+
			name("524901", "pt-BR", "Moscou", "1")+
			name("524901", "link", "https://example.org"))
	return dir
}

func writeZip(t testing.TB, path, name, content string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	archive := zip.NewWriter(file)
	w, err := archive.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
}
