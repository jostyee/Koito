package mbz

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/gabehf/koito/internal/logger"
	"github.com/google/uuid"
)

type MusicBrainzReleaseGroup struct {
	ID               string                      `json:"id"`
	Title            string                      `json:"title"`
	Type             string                      `json:"primary-type"`
	SecondaryTypes   []string                    `json:"secondary-types"`
	FirstReleaseDate string                      `json:"first-release-date"`
	Disambiguation   string                      `json:"disambiguation"`
	ArtistCredit     []MusicBrainzArtistCredit   `json:"artist-credit"`
	Releases         []MusicBrainzRelease        `json:"releases"`
	Genres           []MusicBrainzTag            `json:"genres"`
	Tags             []MusicBrainzTag            `json:"tags"`
	Annotation       string                      `json:"annotation"`
	Relations        []MusicBrainzArtistRelation `json:"relations"`
}
type MusicBrainzRelease struct {
	Title              string                      `json:"title"`
	ID                 string                      `json:"id"`
	Date               string                      `json:"date"`
	Country            string                      `json:"country"`
	Status             string                      `json:"status"`
	Barcode            string                      `json:"barcode"`
	Disambiguation     string                      `json:"disambiguation"`
	ArtistCredit       []MusicBrainzArtistCredit   `json:"artist-credit"`
	TextRepresentation TextRepresentation          `json:"text-representation"`
	ReleaseGroup       *MusicBrainzReleaseGroup    `json:"release-group"`
	LabelInfo          []MusicBrainzLabelInfo      `json:"label-info"`
	Genres             []MusicBrainzTag            `json:"genres"`
	Tags               []MusicBrainzTag            `json:"tags"`
	Annotation         string                      `json:"annotation"`
	Relations          []MusicBrainzArtistRelation `json:"relations"`
}
type MusicBrainzLabelInfo struct {
	CatalogNumber string `json:"catalog-number"`
	Label         *struct {
		Name string `json:"name"`
	} `json:"label"`
}
type MusicBrainzArtistCredit struct {
	Artist MusicBrainzArtist `json:"artist"`
	Name   string            `json:"name"`
}
type TextRepresentation struct {
	Language string `json:"language"`
	Script   string `json:"script"`
}

// MusicBrainzAlbumInfo is the normalized release/release-group metadata + biography fetched from
// MusicBrainz (and optionally enriched with the linked Wikipedia summary).
type MusicBrainzAlbumInfo struct {
	ReleaseGroupID   string
	PrimaryType      string
	SecondaryTypes   []string
	FirstReleaseDate string
	ReleaseDate      string
	Country          string
	Status           string
	Label            string
	CatalogNumber    string
	Barcode          string
	Disambiguation   string
	Genres           []string
	Annotation       string
	Bio              string
	BioURL           string
	OfficialURL      string
}

const (
	releaseGroupFmtStr     = "%s/ws/2/release-group/%s?inc=releases+artists"
	releaseFmtStr          = "%s/ws/2/release/%s?inc=artists"
	releaseInfoFmtStr      = "%s/ws/2/release/%s?inc=release-groups+artists+labels+genres+tags+annotation+url-rels"
	releaseGroupInfoFmtStr = "%s/ws/2/release-group/%s?inc=artists+genres+tags+annotation+url-rels"
	maxAlbumGenres         = 8
)

func (c *MusicBrainzClient) GetReleaseGroup(ctx context.Context, id uuid.UUID) (*MusicBrainzReleaseGroup, error) {
	mbzRG := new(MusicBrainzReleaseGroup)
	err := c.getEntity(ctx, releaseGroupFmtStr, id, mbzRG)
	if err != nil {
		return nil, fmt.Errorf("GetReleaseGroup: %w", err)
	}
	return mbzRG, nil
}

func (c *MusicBrainzClient) GetRelease(ctx context.Context, id uuid.UUID) (*MusicBrainzRelease, error) {
	mbzRelease := new(MusicBrainzRelease)
	err := c.getEntity(ctx, releaseFmtStr, id, mbzRelease)
	if err != nil {
		return nil, fmt.Errorf("GetRelease: %w", err)
	}
	return mbzRelease, nil
}

func (c *MusicBrainzClient) GetReleaseTitles(ctx context.Context, RGID uuid.UUID) ([]string, error) {
	releaseGroup, err := c.GetReleaseGroup(ctx, RGID)
	if err != nil {
		return nil, fmt.Errorf("GetReleaseTitles: %w", err)
	}

	var titles []string
	for _, release := range releaseGroup.Releases {
		if !slices.Contains(titles, release.Title) {
			titles = append(titles, release.Title)
		}
	}

	return titles, nil
}

func ReleaseGroupToTitles(rg *MusicBrainzReleaseGroup) []string {
	var titles []string
	for _, release := range rg.Releases {
		if !slices.Contains(titles, release.Title) {
			titles = append(titles, release.Title)
		}
	}
	return titles
}

// Searches for Pseudo-Releases of release groups with Latin script, and returns them as an array
func (c *MusicBrainzClient) GetLatinTitles(ctx context.Context, id uuid.UUID) ([]string, error) {
	rg, err := c.GetReleaseGroup(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("GetLatinTitles: %w", err)
	}
	titles := make([]string, 0)
	for _, r := range rg.Releases {
		if r.Status == "Pseudo-Release" && r.TextRepresentation.Script == "Latn" { // not a typo
			titles = append(titles, r.Title)
		}
	}
	return titles, nil
}

// GetAlbumInfo fetches structured metadata for an album from MusicBrainz.
// Koito stores release MBIDs on albums, so it queries the release first (and enriches with the
// parent release-group for Wikipedia/Wikidata links & annotations), falling back to a direct
// release-group lookup if the MBID is a release-group ID.
func (c *MusicBrainzClient) GetAlbumInfo(ctx context.Context, id uuid.UUID) (*MusicBrainzAlbumInfo, error) {
	l := logger.FromContext(ctx)

	info := &MusicBrainzAlbumInfo{}
	var wikipediaURL, wikidataURL string
	var title string
	var artistCredits []MusicBrainzArtistCredit
	var textRep TextRepresentation

	release := new(MusicBrainzRelease)
	if err := c.getEntity(ctx, releaseInfoFmtStr, id, release); err == nil {
		title = release.Title
		artistCredits = release.ArtistCredit
		textRep = release.TextRepresentation

		info.ReleaseDate = strings.TrimSpace(release.Date)
		info.Country = strings.TrimSpace(release.Country)
		info.Status = strings.TrimSpace(release.Status)
		info.Barcode = strings.TrimSpace(release.Barcode)
		info.Disambiguation = strings.TrimSpace(release.Disambiguation)
		info.Annotation = strings.TrimSpace(release.Annotation)

		for _, li := range release.LabelInfo {
			if info.Label == "" && li.Label != nil && strings.TrimSpace(li.Label.Name) != "" {
				info.Label = strings.TrimSpace(li.Label.Name)
			}
			if info.CatalogNumber == "" && strings.TrimSpace(li.CatalogNumber) != "" {
				info.CatalogNumber = strings.TrimSpace(li.CatalogNumber)
			}
			if info.Label != "" && info.CatalogNumber != "" {
				break
			}
		}

		extractRelationURLs(release.Relations, &info.OfficialURL, &wikipediaURL, &wikidataURL)

		if rg := release.ReleaseGroup; rg != nil {
			info.ReleaseGroupID = strings.TrimSpace(rg.ID)
			info.PrimaryType = strings.TrimSpace(rg.Type)
			info.SecondaryTypes = cleanStringSlice(rg.SecondaryTypes)
			info.FirstReleaseDate = strings.TrimSpace(rg.FirstReleaseDate)
			if info.Disambiguation == "" {
				info.Disambiguation = strings.TrimSpace(rg.Disambiguation)
			}
			if len(artistCredits) == 0 {
				artistCredits = rg.ArtistCredit
			}
			// Release-group genres/tags are usually much richer than individual release tags
			genres := extractTopTags(rg.Genres, rg.Tags, maxAlbumGenres)
			if len(genres) == 0 {
				genres = extractTopTags(release.Genres, release.Tags, maxAlbumGenres)
			}
			info.Genres = genres

			// Fetch release-group URL relations & annotation (where Wikipedia/Wikidata links live)
			if rgID, err := uuid.Parse(rg.ID); err == nil {
				rgFull := new(MusicBrainzReleaseGroup)
				if err := c.getEntity(ctx, releaseGroupInfoFmtStr, rgID, rgFull); err == nil {
					if info.Annotation == "" {
						info.Annotation = strings.TrimSpace(rgFull.Annotation)
					}
					if len(info.Genres) == 0 {
						info.Genres = extractTopTags(rgFull.Genres, rgFull.Tags, maxAlbumGenres)
					}
					if len(artistCredits) == 0 {
						artistCredits = rgFull.ArtistCredit
					}
					extractRelationURLs(rgFull.Relations, &info.OfficialURL, &wikipediaURL, &wikidataURL)
				} else {
					l.Debug().Err(err).Msg("GetAlbumInfo: Could not fetch parent release-group details")
				}
			}
		} else {
			info.Genres = extractTopTags(release.Genres, release.Tags, maxAlbumGenres)
		}
	} else {
		// Fallback: treat the ID as a release-group ID directly
		rg := new(MusicBrainzReleaseGroup)
		if rgErr := c.getEntity(ctx, releaseGroupInfoFmtStr, id, rg); rgErr != nil {
			return nil, fmt.Errorf("GetAlbumInfo: %w", err)
		}
		title = rg.Title
		artistCredits = rg.ArtistCredit
		info.ReleaseGroupID = strings.TrimSpace(rg.ID)
		info.PrimaryType = strings.TrimSpace(rg.Type)
		info.SecondaryTypes = cleanStringSlice(rg.SecondaryTypes)
		info.FirstReleaseDate = strings.TrimSpace(rg.FirstReleaseDate)
		info.Disambiguation = strings.TrimSpace(rg.Disambiguation)
		info.Annotation = strings.TrimSpace(rg.Annotation)
		info.Genres = extractTopTags(rg.Genres, rg.Tags, maxAlbumGenres)
		extractRelationURLs(rg.Relations, &info.OfficialURL, &wikipediaURL, &wikidataURL)
	}

	preferZh := isEastAsianAlbum(title, artistCredits, textRep)
	bio, bioURL, err := fetchWikipediaBio(ctx, c.userAgent, wikipediaURL, wikidataURL, preferZh)
	if err != nil {
		l.Debug().Err(err).Msg("GetAlbumInfo: Could not fetch Wikipedia bio (continuing with MusicBrainz metadata)")
	} else {
		info.Bio = bio
		info.BioURL = bioURL
	}

	return info, nil
}

func extractRelationURLs(rels []MusicBrainzArtistRelation, officialURL, wikipediaURL, wikidataURL *string) {
	for _, rel := range rels {
		if rel.URL == nil || rel.URL.Resource == "" {
			continue
		}
		res := strings.TrimSpace(rel.URL.Resource)
		switch strings.ToLower(rel.Type) {
		case "official homepage":
			if *officialURL == "" && !rel.Ended {
				*officialURL = res
			}
		case "wikipedia":
			if *wikipediaURL == "" {
				*wikipediaURL = res
			}
		case "wikidata":
			if *wikidataURL == "" {
				*wikidataURL = res
			}
		}
	}
}

func cleanStringSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

var eastAsianLanguages = map[string]bool{
	"zho": true,
	"cmn": true,
	"yue": true,
	"jpn": true,
	"kor": true,
}

var eastAsianScripts = map[string]bool{
	"Hani": true,
	"Hans": true,
	"Hant": true,
	"Jpan": true,
	"Kore": true,
	"Hira": true,
	"Kana": true,
	"Hang": true,
}

func isEastAsianAlbum(title string, artistCredits []MusicBrainzArtistCredit, textRep TextRepresentation) bool {
	for i := range artistCredits {
		if isEastAsianArtist(&artistCredits[i].Artist) {
			return true
		}
	}
	for _, r := range title {
		if unicode.Is(unicode.Han, r) ||
			unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) ||
			unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	if eastAsianLanguages[strings.ToLower(strings.TrimSpace(textRep.Language))] ||
		eastAsianScripts[strings.TrimSpace(textRep.Script)] {
		return true
	}
	return false
}
