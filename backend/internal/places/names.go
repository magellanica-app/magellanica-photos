package places

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Name is where a photo was taken, in one language.
type Name struct {
	District string `json:"district,omitempty"`
	City     string `json:"city"`
	Region   string `json:"region,omitempty"`
	// Country is the ISO 3166 code; the interface names it.
	Country string `json:"country"`
}

// Names returns the places of the photos that have one, in the language, or
// under GeoNames' own name where it has none. A place chosen for another
// location than the photo's current one is left out.
func Names(ctx context.Context, pool *pgxpool.Pool, photoIDs []int64, language string) (map[int64]Name, error) {
	rows, err := pool.Query(ctx, `
		SELECT pp.photo_id,
		       coalesce(d.names ->> $2, d.names ->> '', ''),
		       coalesce(c.names ->> $2, c.names ->> ''),
		       coalesce(r.names ->> $2, r.names ->> '', ''),
		       -- A region that shares a name with its city in any language is the city's own.
		       EXISTS (SELECT 1 FROM jsonb_each_text(r.names) rn JOIN jsonb_each_text(c.names) cn ON rn.value = cn.value),
		       c.country
		FROM photo_places pp
		JOIN photos p ON p.id = pp.photo_id AND p.latitude = pp.latitude AND p.longitude = pp.longitude
		JOIN places c ON c.id = pp.city_id
		LEFT JOIN places d ON d.id = pp.district_id
		LEFT JOIN place_regions r ON r.code = c.region
		WHERE pp.photo_id = ANY($1::bigint[])`, photoIDs, language)
	if err != nil {
		return nil, err
	}
	out := map[int64]Name{}
	var id int64
	var n Name
	var own bool
	_, err = pgx.ForEachRow(rows, []any{&id, &n.District, &n.City, &n.Region, &own, &n.Country}, func() error {
		name := n
		// A city that is its own region, such as Moscow, is named once.
		if own || name.Region == name.City {
			name.Region = ""
		}
		out[id] = name
		return nil
	})
	return out, err
}
