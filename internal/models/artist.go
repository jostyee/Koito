package models

import "github.com/google/uuid"

type Artist struct {
	ID           int32      `json:"id"`
	MbzID        *uuid.UUID `json:"musicbrainz_id"`
	Name         string     `json:"name"`
	Aliases      []string   `json:"aliases"`
	Image        ImageList  `json:"image"`
	ListenCount  int64      `json:"listen_count"`
	TimeListened int64      `json:"time_listened"`
	FirstListen  int64      `json:"first_listen"`
	IsPrimary    bool       `json:"is_primary,omitempty"`
	AllTimeRank  int64      `json:"all_time_rank"`
}

type ImageList struct {
	XS     string `json:"xs"`
	Small  string `json:"small"`
	Medium string `json:"medium"`
	Large  string `json:"large"`
	XL     string `json:"xl"`
}

type SimpleArtist struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

type ArtistWithFullAliases struct {
	ID           int32      `json:"id"`
	MbzID        *uuid.UUID `json:"musicbrainz_id"`
	Name         string     `json:"name"`
	Aliases      []Alias    `json:"aliases"`
	Image        *uuid.UUID `json:"image"`
	ImageSource  string     `json:"image_source,omitempty"`
	ListenCount  int64      `json:"listen_count"`
	TimeListened int64      `json:"time_listened"`
	FirstListen  int64      `json:"first_listen"`
	IsPrimary    bool       `json:"is_primary,omitempty"`
}

type ArtistInfo struct {
	ArtistID       int32      `json:"artist_id"`
	MbzID          *uuid.UUID `json:"musicbrainz_id,omitempty"`
	Type           string     `json:"type,omitempty"`
	Gender         string     `json:"gender,omitempty"`
	Disambiguation string     `json:"disambiguation,omitempty"`
	Area           string     `json:"area,omitempty"`
	BeginArea      string     `json:"begin_area,omitempty"`
	LifeSpanBegin  string     `json:"life_span_begin,omitempty"`
	LifeSpanEnd    string     `json:"life_span_end,omitempty"`
	LifeSpanEnded  bool       `json:"life_span_ended"`
	Genres         []string   `json:"genres"`
	Annotation     string     `json:"annotation,omitempty"`
	Bio            string     `json:"bio,omitempty"`
	BioURL         string     `json:"bio_url,omitempty"`
	OfficialURL    string     `json:"official_url,omitempty"`
	FetchedAt      int64      `json:"fetched_at"`
}
