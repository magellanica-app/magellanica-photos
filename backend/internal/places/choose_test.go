package places

import "testing"

func TestChoose(t *testing.T) {
	moscow := place{ID: 1, Latitude: 55.75222, Longitude: 37.61556, Country: "RU", Region: "RU.48", Feature: "PPLC", Population: 10381222}
	zamoskvorechye := place{ID: 2, Latitude: 55.7343, Longitude: 37.6350, Country: "RU", Region: "RU.48", Feature: "PPLX", Population: 50000}
	annino := place{ID: 3, Latitude: 55.5835, Longitude: 37.5980, Country: "RU", Region: "RU.48", Feature: "PPLX", Population: 150000}
	village := place{ID: 4, Latitude: 56.5, Longitude: 39.0, Country: "RU", Region: "RU.83", Feature: "PPL", Population: 1200}
	fijian := place{ID: 5, Latitude: -16.8, Longitude: -179.99, Country: "FJ", Region: "FJ.01", Feature: "PPL", Population: 2000}
	khimki := place{ID: 6, Latitude: 55.9001, Longitude: 37.4285, Country: "RU", Region: "RU.47", Feature: "PPLA2", Population: 239967}
	all := []place{moscow, zamoskvorechye, annino, village, fijian, khimki}

	for _, c := range []struct {
		name           string
		lat, lon       float64
		district, city int64
	}{
		{"the middle of a city names no district", 55.754, 37.621, 0, 1},
		{"a district of a city", 55.57, 37.58, 3, 1},
		{"a village", 56.52, 39.01, 0, 4},
		{"a suburb in another region", 55.89, 37.44, 0, 6},
		{"across the 180th meridian", -16.8, 179.99, 0, 5},
		{"nothing near", 43.0, 35.0, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			district, city := choose(c.lat, c.lon, all)
			if district != c.district || city != c.city {
				t.Errorf("choose = %d, %d, want %d, %d", district, city, c.district, c.city)
			}
		})
	}
}
