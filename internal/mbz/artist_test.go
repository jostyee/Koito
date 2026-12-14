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

func TestExtractTopTags(t *testing.T) {
	genres := []MusicBrainzTag{
		{Name: "rock", Count: 2},
		{Name: "psychedelic rock", Count: 10},
		{Name: "blues rock", Count: 5},
		{Name: "negative", Count: -1},
	}
	assert.Equal(t, []string{"psychedelic rock", "blues rock"}, extractTopTags(genres, nil, 2))

	// Falls back to tags when genres is empty
	tags := []MusicBrainzTag{
		{Name: "indie", Count: 3},
		{Name: "ambient", Count: 7},
	}
	assert.Equal(t, []string{"ambient", "indie"}, extractTopTags(nil, tags, 5))
}

func TestParseWikipediaAndWikidataURLs(t *testing.T) {
	lang, title := parseWikipediaURL("https://en.wikipedia.org/wiki/The_Jimi_Hendrix_Experience")
	assert.Equal(t, "en", lang)
	assert.Equal(t, "The_Jimi_Hendrix_Experience", title)

	lang, title = parseWikipediaURL("https://zh.wikipedia.org/wiki/%E5%91%A8%E6%9D%B0%E4%BC%A6")
	assert.Equal(t, "zh", lang)
	assert.Equal(t, "周杰伦", title)

	assert.Equal(t, "Q1407424", parseWikidataID("https://www.wikidata.org/wiki/Q1407424"))
	assert.Equal(t, "", parseWikidataID("https://example.com/not-wikidata"))
}

func TestGetArtistInfo(t *testing.T) {
	mbid := uuid.MustParse("33b3c323-77c2-417c-a5b4-af7e6a111cc9")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/ws/2/artist/"+mbid.String(), r.URL.Path)
		assert.Contains(t, r.URL.RawQuery, "inc=genres+tags+annotation+url-rels")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":           "The Jimi Hendrix Experience",
			"type":           "Group",
			"disambiguation": "US-UK psychedelic rock band",
			"area":           map[string]any{"name": "United Kingdom"},
			"begin-area":     map[string]any{"name": "London"},
			"life-span":      map[string]any{"begin": "1966", "end": "1969-06", "ended": true},
			"annotation":     "Legendary rock trio.",
			"genres": []map[string]any{
				{"name": "acid rock", "count": 4},
				{"name": "psychedelic rock", "count": 15},
			},
			"relations": []map[string]any{
				{"type": "official homepage", "ended": false, "url": map[string]any{"resource": "https://www.jimihendrix.com/"}},
			},
		})
	}))
	defer srv.Close()

	client := &MusicBrainzClient{
		url:          srv.URL,
		userAgent:    "Koito-test/1.0",
		requestQueue: queue.NewRequestQueue(10, 10),
	}
	defer client.Shutdown()

	info, err := client.GetArtistInfo(context.Background(), mbid)
	require.NoError(t, err)
	assert.Equal(t, "Group", info.Type)
	assert.Equal(t, "US-UK psychedelic rock band", info.Disambiguation)
	assert.Equal(t, "United Kingdom", info.Area)
	assert.Equal(t, "London", info.BeginArea)
	assert.Equal(t, "1966", info.LifeSpanBegin)
	assert.Equal(t, "1969-06", info.LifeSpanEnd)
	assert.True(t, info.LifeSpanEnded)
	assert.Equal(t, []string{"psychedelic rock", "acid rock"}, info.Genres)
	assert.Equal(t, "Legendary rock trio.", info.Annotation)
	assert.Equal(t, "https://www.jimihendrix.com/", info.OfficialURL)
}

func TestIsEastAsianArtist(t *testing.T) {
	assert.True(t, isEastAsianArtist(&MusicBrainzArtist{Name: "RADWIMPS", Country: "JP"}))
	assert.True(t, isEastAsianArtist(&MusicBrainzArtist{Name: "BTS", Country: "KR"}))
	assert.True(t, isEastAsianArtist(&MusicBrainzArtist{Name: "Mayday", Area: MusicBrainzArea{Name: "Taiwan", Iso3166_1Codes: []string{"TW"}}}))
	assert.True(t, isEastAsianArtist(&MusicBrainzArtist{Name: "周杰伦"}))
	assert.True(t, isEastAsianArtist(&MusicBrainzArtist{Name: "宇多田ヒカル"}))
	assert.True(t, isEastAsianArtist(&MusicBrainzArtist{Name: "아이유"}))

	assert.False(t, isEastAsianArtist(&MusicBrainzArtist{Name: "The Jimi Hendrix Experience", Country: "GB", Area: MusicBrainzArea{Name: "United Kingdom"}}))
	assert.False(t, isEastAsianArtist(&MusicBrainzArtist{Name: "Daft Punk", Country: "FR", Area: MusicBrainzArea{Name: "France"}}))
	assert.False(t, isEastAsianArtist(&MusicBrainzArtist{Name: "Taylor Swift", Country: "US"}))
}
