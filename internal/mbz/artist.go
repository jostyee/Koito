package mbz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/gabehf/koito/internal/logger"
	"github.com/google/uuid"
)

type MusicBrainzArtist struct {
	Name           string                      `json:"name"`
	SortName       string                      `json:"sort-name"`
	Type           string                      `json:"type"`
	Gender         string                      `json:"gender"`
	Disambiguation string                      `json:"disambiguation"`
	Country        string                      `json:"country"`
	Area           MusicBrainzArea             `json:"area"`
	BeginArea      MusicBrainzArea             `json:"begin-area"`
	LifeSpan       MusicBrainzLifeSpan         `json:"life-span"`
	Aliases        []MusicBrainzArtistAlias    `json:"aliases"`
	Genres         []MusicBrainzTag            `json:"genres"`
	Tags           []MusicBrainzTag            `json:"tags"`
	Annotation     string                      `json:"annotation"`
	Relations      []MusicBrainzArtistRelation `json:"relations"`
}

type MusicBrainzLifeSpan struct {
	Begin string `json:"begin"`
	End   string `json:"end"`
	Ended bool   `json:"ended"`
}

type MusicBrainzTag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type MusicBrainzArtistRelation struct {
	Type  string `json:"type"`
	Ended bool   `json:"ended"`
	URL   *struct {
		Resource string `json:"resource"`
	} `json:"url"`
}

type MusicBrainzArtistAlias struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Primary bool   `json:"primary"`
}

// MusicBrainzArtistInfo is the normalized artist metadata + biography fetched from MusicBrainz
// (and optionally enriched with the linked Wikipedia summary).
type MusicBrainzArtistInfo struct {
	Type           string
	Gender         string
	Disambiguation string
	Area           string
	BeginArea      string
	LifeSpanBegin  string
	LifeSpanEnd    string
	LifeSpanEnded  bool
	Genres         []string
	Annotation     string
	Bio            string
	BioURL         string
	OfficialURL    string
}

const (
	artistAliasFmtStr = "%s/ws/2/artist/%s?inc=aliases"
	artistInfoFmtStr  = "%s/ws/2/artist/%s?inc=genres+tags+annotation+url-rels"
	maxArtistGenres   = 8
)

func (c *MusicBrainzClient) getArtist(ctx context.Context, id uuid.UUID) (*MusicBrainzArtist, error) {
	mbzArtist := new(MusicBrainzArtist)
	err := c.getEntity(ctx, artistAliasFmtStr, id, mbzArtist)
	if err != nil {
		return nil, fmt.Errorf("getArtist: %w", err)
	}
	return mbzArtist, nil
}

// Returns the artist name at index 0, and all primary aliases after.
func (c *MusicBrainzClient) GetArtistPrimaryAliases(ctx context.Context, id uuid.UUID) ([]string, error) {
	l := logger.FromContext(ctx)
	artist, err := c.getArtist(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("GetArtistPrimaryAliases: %w", err)
	}
	if artist == nil {
		return nil, errors.New("GetArtistPrimaryAliases: artist could not be found by musicbrainz")
	}
	ret := make([]string, 1)
	ret[0] = artist.Name
	for _, alias := range artist.Aliases {
		if alias.Primary && !slices.Contains(ret, alias.Name) {
			l.Debug().Msgf("Found primary alias '%s' for artist '%s'", alias.Name, artist.Name)
			ret = append(ret, alias.Name)
		}
	}
	return ret, nil
}

// GetArtistInfo fetches structured artist metadata from MusicBrainz and, if a Wikipedia or
// Wikidata relation is present, retrieves the Wikipedia summary extract (best-effort).
func (c *MusicBrainzClient) GetArtistInfo(ctx context.Context, id uuid.UUID) (*MusicBrainzArtistInfo, error) {
	l := logger.FromContext(ctx)
	mbzArtist := new(MusicBrainzArtist)
	if err := c.getEntity(ctx, artistInfoFmtStr, id, mbzArtist); err != nil {
		return nil, fmt.Errorf("GetArtistInfo: %w", err)
	}

	info := &MusicBrainzArtistInfo{
		Type:           strings.TrimSpace(mbzArtist.Type),
		Gender:         strings.TrimSpace(mbzArtist.Gender),
		Disambiguation: strings.TrimSpace(mbzArtist.Disambiguation),
		Area:           strings.TrimSpace(mbzArtist.Area.Name),
		BeginArea:      strings.TrimSpace(mbzArtist.BeginArea.Name),
		LifeSpanBegin:  strings.TrimSpace(mbzArtist.LifeSpan.Begin),
		LifeSpanEnd:    strings.TrimSpace(mbzArtist.LifeSpan.End),
		LifeSpanEnded:  mbzArtist.LifeSpan.Ended,
		Genres:         extractTopTags(mbzArtist.Genres, mbzArtist.Tags, maxArtistGenres),
		Annotation:     strings.TrimSpace(mbzArtist.Annotation),
	}

	var wikipediaURL, wikidataURL string
	for _, rel := range mbzArtist.Relations {
		if rel.URL == nil || rel.URL.Resource == "" {
			continue
		}
		res := strings.TrimSpace(rel.URL.Resource)
		switch strings.ToLower(rel.Type) {
		case "official homepage":
			if info.OfficialURL == "" && !rel.Ended {
				info.OfficialURL = res
			}
		case "wikipedia":
			if wikipediaURL == "" {
				wikipediaURL = res
			}
		case "wikidata":
			if wikidataURL == "" {
				wikidataURL = res
			}
		}
	}

	// Best-effort Wikipedia summary lookup (same source MusicBrainz uses on its artist pages).
	// Prefer Chinese Wikipedia for East Asian artists and English Wikipedia for Western/other artists.
	preferZh := isEastAsianArtist(mbzArtist)
	bio, bioURL, err := fetchWikipediaBio(ctx, c.userAgent, wikipediaURL, wikidataURL, preferZh)
	if err != nil {
		l.Debug().Err(err).Msg("GetArtistInfo: Could not fetch Wikipedia bio (continuing with MusicBrainz metadata)")
	} else {
		info.Bio = bio
		info.BioURL = bioURL
	}

	return info, nil
}

var eastAsianCountryCodes = map[string]bool{
	"CN": true,
	"TW": true,
	"HK": true,
	"MO": true,
	"JP": true,
	"KR": true,
	"KP": true,
}

var eastAsianAreaNames = map[string]bool{
	"china":       true,
	"taiwan":      true,
	"hong kong":   true,
	"macao":       true,
	"macau":       true,
	"japan":       true,
	"south korea": true,
	"north korea": true,
	"korea":       true,
}

func isEastAsianArtist(artist *MusicBrainzArtist) bool {
	if artist == nil {
		return false
	}
	if eastAsianCountryCodes[strings.ToUpper(strings.TrimSpace(artist.Country))] {
		return true
	}
	for _, code := range artist.Area.Iso3166_1Codes {
		if eastAsianCountryCodes[strings.ToUpper(strings.TrimSpace(code))] {
			return true
		}
	}
	for _, code := range artist.BeginArea.Iso3166_1Codes {
		if eastAsianCountryCodes[strings.ToUpper(strings.TrimSpace(code))] {
			return true
		}
	}
	if eastAsianAreaNames[strings.ToLower(strings.TrimSpace(artist.Area.Name))] ||
		eastAsianAreaNames[strings.ToLower(strings.TrimSpace(artist.BeginArea.Name))] {
		return true
	}
	for _, r := range artist.Name {
		if unicode.Is(unicode.Han, r) ||
			unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) ||
			unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	return false
}

func extractTopTags(genres, tags []MusicBrainzTag, limit int) []string {
	source := genres
	if len(source) == 0 {
		source = tags
	}
	if len(source) == 0 {
		return nil
	}
	copied := make([]MusicBrainzTag, 0, len(source))
	for _, t := range source {
		name := strings.TrimSpace(t.Name)
		if name != "" && t.Count >= 0 {
			copied = append(copied, MusicBrainzTag{Name: name, Count: t.Count})
		}
	}
	sort.SliceStable(copied, func(i, j int) bool {
		if copied[i].Count != copied[j].Count {
			return copied[i].Count > copied[j].Count
		}
		return copied[i].Name < copied[j].Name
	})
	out := make([]string, 0, min(limit, len(copied)))
	for _, t := range copied {
		if !slices.Contains(out, t.Name) {
			out = append(out, t.Name)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

func fetchWikipediaBio(ctx context.Context, userAgent, wikipediaURL, wikidataURL string, preferZh bool) (string, string, error) {
	if wikipediaURL == "" && wikidataURL == "" {
		return "", "", nil
	}

	client := &http.Client{Timeout: 8 * time.Second}
	wantLang := "en"
	if preferZh {
		wantLang = "zh"
	}

	var directLang, directTitle string
	if wikipediaURL != "" {
		directLang, directTitle = parseWikipediaURL(wikipediaURL)
	}

	var lang, title string
	if directLang == wantLang && directTitle != "" {
		lang, title = directLang, directTitle
	} else if wikidataURL != "" {
		if qid := parseWikidataID(wikidataURL); qid != "" {
			var err error
			lang, title, err = resolveWikipediaFromWikidata(ctx, client, userAgent, qid, preferZh)
			if err != nil && directTitle == "" {
				return "", "", err
			}
		}
	}
	if (lang == "" || title == "") && directLang != "" && directTitle != "" {
		lang, title = directLang, directTitle
	}
	if lang == "" || title == "" {
		return "", "", nil
	}

	summaryURL := fmt.Sprintf("https://%s.wikipedia.org/api/rest_v1/page/summary/%s",
		lang, url.PathEscape(strings.ReplaceAll(title, " ", "_")))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, summaryURL, nil)
	if err != nil {
		return "", "", err
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("wikipedia summary status: %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", err
	}

	var parsed struct {
		Extract     string `json:"extract"`
		ContentURLs struct {
			Desktop struct {
				Page string `json:"page"`
			} `json:"desktop"`
		} `json:"content_urls"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", "", err
	}

	pageURL := strings.TrimSpace(parsed.ContentURLs.Desktop.Page)
	if pageURL == "" {
		pageURL = fmt.Sprintf("https://%s.wikipedia.org/wiki/%s", lang, url.PathEscape(strings.ReplaceAll(title, " ", "_")))
	}
	return strings.TrimSpace(parsed.Extract), pageURL, nil
}

func parseWikipediaURL(raw string) (lang, title string) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", ""
	}
	hostParts := strings.Split(u.Hostname(), ".")
	if len(hostParts) < 3 || hostParts[len(hostParts)-2] != "wikipedia" {
		return "", ""
	}
	lang = hostParts[0]
	const prefix = "/wiki/"
	if !strings.HasPrefix(u.Path, prefix) {
		return "", ""
	}
	title, err = url.PathUnescape(strings.TrimPrefix(u.Path, prefix))
	if err != nil {
		return "", ""
	}
	return lang, title
}

func parseWikidataID(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	last := parts[len(parts)-1]
	if strings.HasPrefix(last, "Q") && len(last) > 1 {
		return last
	}
	return ""
}

func resolveWikipediaFromWikidata(ctx context.Context, client *http.Client, userAgent, qid string, preferZh bool) (lang, title string, err error) {
	apiURL := fmt.Sprintf("https://www.wikidata.org/w/api.php?action=wbgetentities&ids=%s&props=sitelinks&format=json", url.QueryEscape(qid))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", "", err
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("wikidata status: %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", err
	}

	var parsed struct {
		Entities map[string]struct {
			Sitelinks map[string]struct {
				Site  string `json:"site"`
				Title string `json:"title"`
			} `json:"sitelinks"`
		} `json:"entities"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", "", err
	}

	entity, ok := parsed.Entities[qid]
	if !ok {
		return "", "", nil
	}

	prefs := []struct {
		key  string
		lang string
	}{
		{"enwiki", "en"},
		{"zhwiki", "zh"},
	}
	if preferZh {
		prefs = []struct {
			key  string
			lang string
		}{
			{"zhwiki", "zh"},
			{"enwiki", "en"},
		}
	}

	for _, pref := range prefs {
		if sl, ok := entity.Sitelinks[pref.key]; ok && sl.Title != "" {
			return pref.lang, sl.Title, nil
		}
	}
	return "", "", nil
}
