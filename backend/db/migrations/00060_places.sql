-- +goose Up

-- Populated places of GeoNames, filled by the load-places command. names maps a
-- language to the name in it; "" holds the name GeoNames lists the place under.
CREATE TABLE places (
    id         bigint PRIMARY KEY,
    latitude   double precision NOT NULL,
    longitude  double precision NOT NULL,
    country    text NOT NULL,
    region     text NOT NULL,
    county     text NOT NULL,
    feature    text NOT NULL,
    population bigint NOT NULL,
    names      jsonb NOT NULL
);
CREATE INDEX places_location_idx ON places (latitude, longitude);

-- First-level divisions of countries, by the "country.code" of places.
CREATE TABLE place_regions (
    code  text PRIMARY KEY,
    names jsonb NOT NULL
);

-- One row once places are loaded. Each load raises the version, so that the
-- places of photos are chosen again.
CREATE TABLE place_dataset (
    id        boolean PRIMARY KEY DEFAULT true CHECK (id),
    version   bigint NOT NULL,
    loaded_at timestamptz NOT NULL DEFAULT now()
);

-- The place chosen for a photo, with the location and the dataset it was chosen
-- from. A row without a city means that nothing is near.
CREATE TABLE photo_places (
    photo_id    bigint PRIMARY KEY REFERENCES photos (id) ON DELETE CASCADE,
    latitude    double precision NOT NULL,
    longitude   double precision NOT NULL,
    version     bigint NOT NULL,
    district_id bigint,
    city_id     bigint
);

-- +goose Down
DROP TABLE photo_places, place_dataset, place_regions, places;
