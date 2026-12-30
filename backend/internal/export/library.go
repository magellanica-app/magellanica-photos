// Package export lays a user's library out as ordinary files: copies of the originals under their
// own names, in folders by album, with what only the database knows next to them.
//
// Reading the library (this file) knows nothing of how it is written, and laying it out (plan.go,
// names.go) touches no files, so that another format can be added beside write.go.
package export

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// Library is what one user has, without the trash.
type Library struct {
	User   string
	Photos []*Photo // In the order they were added.
	Albums []Album
}

// Photo is one file of the library: a photo, a video, or a file hidden under another one.
type Photo struct {
	ID          int64
	SHA256      []byte
	MIME        string
	Size        int64
	Name        string
	Path        string // Where the original is.
	InFolder    bool   // Whether that is a library folder.
	TakenAt     *time.Time
	Latitude    *float64
	Longitude   *float64
	Description string
	Tags        []string
	Favorite    bool
	Archived    bool
	Rotation    int
	// DateAdded and PlaceAdded tell that the file has no date or place of its own, and that they
	// came with an import or from a phone.
	DateAdded, PlaceAdded bool
	// ShownID is the photo this file is hidden under, as Kind tells, or 0.
	ShownID int64
	Kind    string
}

// Album is an album of the user. Photos are the user's own; Others counts those of other users.
type Album struct {
	Name       string
	Visibility string
	CreatedAt  time.Time
	Photos     []int64
	Others     int
}

// Read reads the libraries of the users as they are at one moment.
func Read(ctx context.Context, pool *pgxpool.Pool, layout storage.Layout, users []store.User) ([]Library, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("start reading the library: %w", err)
	}
	defer tx.Rollback(ctx)
	queries := store.New(tx)
	var libraries []Library
	for _, user := range users {
		library, err := read(ctx, queries, layout, user)
		if err != nil {
			return nil, fmt.Errorf("read the library of %s: %w", user.Login, err)
		}
		libraries = append(libraries, library)
	}
	return libraries, nil
}

func read(ctx context.Context, queries *store.Queries, layout storage.Layout, user store.User) (Library, error) {
	library := Library{User: user.Login}
	var after int64
	for {
		// In batches, as the tags of the files are large and only looked at here.
		rows, err := queries.ExportPhotos(ctx, store.ExportPhotosParams{OwnerID: user.ID, After: after})
		if err != nil {
			return library, err
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			after = row.ID
			own := metadata.TakenAt(row.Exif, storage.IsVideo(row.Mime))
			_, place := metadata.Details(row.Exif)
			library.Photos = append(library.Photos, &Photo{
				ID: row.ID, SHA256: row.Sha256, MIME: row.Mime, Size: row.Size, Name: row.OriginalName,
				Path:     layout.OriginalOf(user.ID, row.Sha256, row.Mime, row.SourcePath),
				InFolder: row.SourcePath != nil,
				TakenAt:  row.TakenAt, Latitude: row.Latitude, Longitude: row.Longitude,
				Description: row.Description, Tags: row.Tags,
				Favorite: row.Favorite, Archived: row.Archived, Rotation: int(row.Rotation),
				DateAdded:  row.TakenAt != nil && own.At == nil,
				PlaceAdded: row.Latitude != nil && place == nil,
				ShownID:    row.ShownID, Kind: row.LinkKind,
			})
		}
	}

	albums, err := queries.ExportAlbums(ctx, user.ID)
	if err != nil {
		return library, err
	}
	members, err := queries.ExportAlbumPhotos(ctx, user.ID)
	if err != nil {
		return library, err
	}
	at := map[int64]int{}
	for i, album := range albums {
		at[album.ID] = i
		library.Albums = append(library.Albums, Album{Name: album.Name, Visibility: album.Visibility, CreatedAt: album.CreatedAt})
	}
	for _, member := range members {
		album := &library.Albums[at[member.AlbumID]]
		if member.Own {
			album.Photos = append(album.Photos, member.PhotoID)
		} else {
			album.Others++
		}
	}
	library.inherit()
	return library, nil
}

// roots maps each photo to the one shown for it, at the top of its links.
func (l *Library) roots() map[int64]*Photo {
	byID := make(map[int64]*Photo, len(l.Photos))
	for _, p := range l.Photos {
		byID[p.ID] = p
	}
	roots := make(map[int64]*Photo, len(l.Photos))
	for _, p := range l.Photos {
		root := p
		// The bound is only against a loop of links, which nothing should make.
		for range len(l.Photos) {
			shown := byID[root.ShownID]
			if shown == nil {
				break
			}
			root = shown
		}
		roots[p.ID] = root
	}
	return roots
}

// inherit gives a RAW, or the original of an edited copy, the description and the tags of the
// photo it is hidden under, which is where the user wrote them.
func (l *Library) inherit() {
	roots := l.roots()
	for _, p := range l.Photos {
		root := roots[p.ID]
		if root == p || p.Kind == storage.LinkLive {
			continue
		}
		if p.Description == "" {
			p.Description = root.Description
		}
		for _, tag := range root.Tags {
			if !slices.ContainsFunc(p.Tags, func(t string) bool { return strings.EqualFold(t, tag) }) {
				p.Tags = append(p.Tags, tag)
			}
		}
	}
}
