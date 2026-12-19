package models

import "github.com/google/uuid"

type Album struct {
	ID             int32          `json:"id"`
	MbzID          *uuid.UUID     `json:"musicbrainz_id"`
	Title          string         `json:"title"`
	Image          ImageList      `json:"image"`
	Artists        []SimpleArtist `json:"artists"`
	VariousArtists bool           `json:"is_various_artists"`
	ListenCount    int64          `json:"listen_count"`
	TimeListened   int64          `json:"time_listened"`
	FirstListen    int64          `json:"first_listen"`
	AllTimeRank    int64          `json:"all_time_rank"`
}

type AlbumInfo struct {
	AlbumID          int32      `json:"album_id"`
	MbzID            *uuid.UUID `json:"musicbrainz_id,omitempty"`
	ReleaseGroupID   string     `json:"release_group_id,omitempty"`
	PrimaryType      string     `json:"primary_type,omitempty"`
	SecondaryTypes   []string   `json:"secondary_types"`
	FirstReleaseDate string     `json:"first_release_date,omitempty"`
	ReleaseDate      string     `json:"release_date,omitempty"`
	Country          string     `json:"country,omitempty"`
	Status           string     `json:"status,omitempty"`
	Label            string     `json:"label,omitempty"`
	CatalogNumber    string     `json:"catalog_number,omitempty"`
	Barcode          string     `json:"barcode,omitempty"`
	Disambiguation   string     `json:"disambiguation,omitempty"`
	Genres           []string   `json:"genres"`
	Annotation       string     `json:"annotation,omitempty"`
	Bio              string     `json:"bio,omitempty"`
	BioURL           string     `json:"bio_url,omitempty"`
	OfficialURL      string     `json:"official_url,omitempty"`
	FetchedAt        int64      `json:"fetched_at"`
}
