package mbz

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gabehf/koito/queue"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetAlbumInfo_ReleaseAndReleaseGroup(t *testing.T) {
	releaseID := uuid.MustParse("9de4f6c9-293c-4481-8ca7-69770eee4f9c")
	rgID := uuid.MustParse("da40e720-2097-3730-8a7f-0c2ddbff4a96")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/ws/2/release/" + releaseID.String():
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":      releaseID.String(),
				"title":   "Are You Experienced",
				"date":    "2020-10-29",
				"country": "US",
				"status":  "Official",
				"barcode": "190758197821",
				"label-info": []map[string]any{
					{
						"catalog-number": "CAPP 19782 SA",
						"label":          map[string]any{"name": "Analogue Productions"},
					},
				},
				"release-group": map[string]any{
					"id":                 rgID.String(),
					"primary-type":       "Album",
					"secondary-types":    []string{},
					"first-release-date": "1967-05-12",
					"genres": []map[string]any{
						{"name": "blues rock", "count": 17},
						{"name": "psychedelic rock", "count": 14},
					},
				},
			})
		case "/ws/2/release-group/" + rgID.String():
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":         rgID.String(),
				"annotation": "Debut studio album.",
				"relations": []map[string]any{
					{"type": "official homepage", "ended": false, "url": map[string]any{"resource": "https://www.jimihendrix.com/music/are-you-experienced/"}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &MusicBrainzClient{
		url:          srv.URL,
		userAgent:    "Koito-test/1.0",
		requestQueue: queue.NewRequestQueue(10, 10),
	}
	defer client.Shutdown()

	info, err := client.GetAlbumInfo(context.Background(), releaseID)
	require.NoError(t, err)
	assert.Equal(t, rgID.String(), info.ReleaseGroupID)
	assert.Equal(t, "Album", info.PrimaryType)
	assert.Equal(t, "1967-05-12", info.FirstReleaseDate)
	assert.Equal(t, "2020-10-29", info.ReleaseDate)
	assert.Equal(t, "US", info.Country)
	assert.Equal(t, "Official", info.Status)
	assert.Equal(t, "Analogue Productions", info.Label)
	assert.Equal(t, "CAPP 19782 SA", info.CatalogNumber)
	assert.Equal(t, "190758197821", info.Barcode)
	assert.Equal(t, []string{"blues rock", "psychedelic rock"}, info.Genres)
	assert.Equal(t, "Debut studio album.", info.Annotation)
	assert.Equal(t, "https://www.jimihendrix.com/music/are-you-experienced/", info.OfficialURL)
}

func TestIsEastAsianAlbum(t *testing.T) {
	assert.True(t, isEastAsianAlbum("Fantasia", []MusicBrainzArtistCredit{{Artist: MusicBrainzArtist{Name: "Jay Chou", Country: "TW"}}}, TextRepresentation{}))
	assert.True(t, isEastAsianAlbum("范特西", nil, TextRepresentation{}))
	assert.True(t, isEastAsianAlbum("First Love", nil, TextRepresentation{Language: "jpn"}))

	// Western album (even if released in Japan) should stay English
	assert.False(t, isEastAsianAlbum("Abbey Road", []MusicBrainzArtistCredit{{Artist: MusicBrainzArtist{Name: "The Beatles", Country: "GB"}}}, TextRepresentation{Language: "eng", Script: "Latn"}))
}
