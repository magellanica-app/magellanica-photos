// Package places names the town or district where a photo was taken, from the
// GeoNames data loaded into the database. Coordinates are not sent anywhere.
package places

import (
	"math"
	"slices"
)

const (
	// maxDistance is how far the nearest place may be to name a photo after it.
	maxDistance = 30.0
	// searchRadius covers maxDistance and the largest radius of a city.
	searchRadius = 40.0
	// cityPopulation is the least population of a place that may hold others.
	cityPopulation = 100_000
	// districtDistance is how far a district's centre may be from a photo.
	districtDistance = 4.0
	// centreMargin: in the middle of a city a district is named only when its
	// centre is clearly closer than the city's own, or the name would be that
	// of a neighbouring district as often as the right one.
	centreMargin = 0.5
	// district is the GeoNames feature code of a section of a populated place.
	district = "PPLX"
)

// place is a populated place near a photo.
type place struct {
	ID        int64
	Latitude  float64
	Longitude float64
	Country   string
	// Region and County are the first and second level divisions of the country.
	Region     string
	County     string
	Feature    string
	Population int64
}

// within tells whether two places are in the same divisions, as far as both
// say. A town in another one is not a part of a city however large.
func (p place) within(city place) bool {
	return p.Region == city.Region && (p.County == "" || city.County == "" || p.County == city.County)
}

// distance is in kilometres.
func distance(lat1, lon1, lat2, lon2 float64) float64 {
	const rad = math.Pi / 180
	a := math.Pow(math.Sin((lat2-lat1)*rad/2), 2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin((lon2-lon1)*rad/2), 2)
	return 2 * 6371 * math.Asin(math.Sqrt(a))
}

// cityRadius guesses how far a city reaches from its centre, from its
// population at 3000 people a square kilometre. GeoNames has no boundaries.
func cityRadius(population int64) float64 {
	return math.Min(searchRadius, math.Sqrt(float64(population)/math.Pi/3000)*1.3+1)
}

// choose picks the city and, inside a large city, the district of a location.
// Both are zero when no place is near.
func choose(lat, lon float64, candidates []place) (districtID, cityID int64) {
	type near struct {
		place
		km float64
	}
	all := make([]near, len(candidates))
	for i, c := range candidates {
		all[i] = near{c, distance(lat, lon, c.Latitude, c.Longitude)}
	}
	slices.SortFunc(all, func(a, b near) int {
		if a.km != b.km {
			if a.km < b.km {
				return -1
			}
			return 1
		}
		return int(a.ID - b.ID)
	})
	if len(all) == 0 || all[0].km > maxDistance {
		return 0, 0
	}
	local := all[0].place

	// The largest city of the same divisions whose radius covers the location.
	var city near
	for _, p := range all {
		if p.Feature != district && local.within(p.place) && p.Population >= cityPopulation &&
			p.km <= cityRadius(p.Population) && p.Population > city.Population {
			city = p
		}
	}
	if city.ID == 0 {
		for _, p := range all {
			if p.Feature != district && p.km <= maxDistance {
				return 0, p.ID
			}
		}
		return 0, all[0].ID
	}
	for _, p := range all {
		if p.ID != city.ID && p.within(city.place) && p.km <= districtDistance && p.Population < city.Population {
			if city.km < all[0].km+centreMargin {
				break
			}
			return p.ID, city.ID
		}
	}
	return 0, city.ID
}
