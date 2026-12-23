package places

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Source is where the GeoNames files are downloaded from. Their data is
// licensed CC BY 4.0.
const Source = "https://download.geonames.org/export/dump/"

const (
	citiesFile  = "cities1000.zip"
	regionsFile = "admin1CodesASCII.txt"
	namesFile   = "alternateNamesV2.zip"
)

// Files are the GeoNames files a load reads.
var Files = []string{citiesFile, regionsFile, namesFile}

// Historical, abandoned and destroyed places, which name nothing today.
var gone = []string{"PPLH", "PPLQ", "PPLW", "PPLCH"}

// variants are the spellings of a language's tag that are taken, the best
// last. The interface has Simplified Chinese and Brazilian Portuguese.
var variants = map[string][]string{
	"zh": {"zh", "zh-Hans", "zh-CN"},
	"pt": {"pt", "pt-BR"},
}

// Download saves the GeoNames files into dir.
func Download(ctx context.Context, client *http.Client, source, dir string, report func(file string)) error {
	for _, name := range Files {
		report(name)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, source+name, nil)
		if err != nil {
			return err
		}
		res, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("download %s: %w", name, err)
		}
		err = save(res, filepath.Join(dir, name))
		res.Body.Close()
		if err != nil {
			return fmt.Errorf("download %s: %w", name, err)
		}
	}
	return nil
}

func save(res *http.Response, path string) error {
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, res.Body)
	return errors.Join(err, file.Close())
}

type row struct {
	place
	names map[string]string
}

// Load replaces the places in the database with those of the files in dir,
// with names in the languages, and tells how many places there are. Nothing
// changes unless all of it succeeds.
func Load(ctx context.Context, pool *pgxpool.Pool, dir string, languages []string) (int, error) {
	// The names wanted, by GeoNames id.
	wanted := map[int64]map[string]string{}

	var cities []row
	err := eachZipLine(filepath.Join(dir, citiesFile), "cities1000.txt", func(f []string) error {
		if len(f) < 15 || slices.Contains(gone, f[7]) {
			return nil
		}
		id, err1 := strconv.ParseInt(f[0], 10, 64)
		lat, err2 := strconv.ParseFloat(f[4], 64)
		lon, err3 := strconv.ParseFloat(f[5], 64)
		population, err4 := strconv.ParseInt(f[14], 10, 64)
		if err := errors.Join(err1, err2, err3, err4); err != nil {
			return fmt.Errorf("place %q: %w", f[0], err)
		}
		names := map[string]string{"": f[1]}
		wanted[id] = names
		cities = append(cities, row{
			place: place{ID: id, Latitude: lat, Longitude: lon, Region: f[8] + "." + f[10], County: f[11], Feature: f[7], Population: population, Country: f[8]},
			names: names,
		})
		return nil
	})
	if err != nil {
		return 0, err
	}
	if len(cities) == 0 {
		return 0, errors.New("no places in " + citiesFile)
	}

	regions := map[string]map[string]string{}
	file, err := os.Open(filepath.Join(dir, regionsFile))
	if err != nil {
		return 0, err
	}
	defer file.Close()
	err = eachLine(file, func(f []string) error {
		if len(f) < 4 {
			return nil
		}
		id, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil {
			return fmt.Errorf("region %q: %w", f[0], err)
		}
		names, ok := wanted[id]
		if !ok {
			names = map[string]string{}
			wanted[id] = names
		}
		if _, ok := names[""]; !ok {
			names[""] = f[1]
		}
		regions[f[0]] = names
		return nil
	})
	if err != nil {
		return 0, err
	}

	// The rank of the name taken so far, for each id and language.
	type key struct {
		id       int64
		language string
	}
	ranks := map[key]int{}
	err = eachZipLine(filepath.Join(dir, namesFile), "alternateNamesV2.txt", func(f []string) error {
		if len(f) < 4 {
			return nil
		}
		language, _, _ := strings.Cut(f[2], "-")
		if !slices.Contains(languages, language) {
			return nil
		}
		id, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			return nil
		}
		names, ok := wanted[id]
		if !ok {
			return nil
		}
		accepted := variants[language]
		if accepted == nil {
			accepted = []string{language}
		}
		variant := slices.Index(accepted, f[2])
		flag := func(i int) bool { return i < len(f) && f[i] == "1" }
		// Columns 6 and 7 mark colloquial and historic names.
		if variant < 0 || flag(6) || flag(7) {
			return nil
		}
		rank := 1 + 2*variant
		if flag(4) { // preferred
			rank += 100
		}
		k := key{id, language}
		if rank > ranks[k] {
			ranks[k] = rank
			names[language] = f[3]
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM places; DELETE FROM place_regions`); err != nil {
		return 0, err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"places"},
		[]string{"id", "latitude", "longitude", "country", "region", "county", "feature", "population", "names"},
		pgx.CopyFromSlice(len(cities), func(i int) ([]any, error) {
			c := cities[i]
			return []any{c.ID, c.Latitude, c.Longitude, c.Country, c.Region, c.County, c.Feature, c.Population, c.names}, nil
		}))
	if err != nil {
		return 0, fmt.Errorf("save the places: %w", err)
	}
	codes := make([]string, 0, len(regions))
	for code := range regions {
		codes = append(codes, code)
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"place_regions"}, []string{"code", "names"},
		pgx.CopyFromSlice(len(codes), func(i int) ([]any, error) {
			return []any{codes[i], regions[codes[i]]}, nil
		}))
	if err != nil {
		return 0, fmt.Errorf("save the regions: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO place_dataset (version) VALUES (1)
		ON CONFLICT (id) DO UPDATE SET version = place_dataset.version + 1, loaded_at = now()`); err != nil {
		return 0, err
	}
	return len(cities), tx.Commit(ctx)
}

// eachZipLine reads the tab-separated lines of a file inside a zip.
func eachZipLine(path, name string, line func([]string) error) error {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", filepath.Base(path), err)
	}
	defer archive.Close()
	file, err := archive.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s holds no %s", filepath.Base(path), name)
	}
	if err != nil {
		return err
	}
	defer file.Close()
	return eachLine(file, line)
}

func eachLine(r io.Reader, line func([]string) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		if err := line(strings.Split(scanner.Text(), "\t")); err != nil {
			return err
		}
	}
	return scanner.Err()
}
