package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
	"github.com/google/uuid"
)

func GetAlbumHandler(store db.AlbumStore) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetAlbumHandler: Received request to retrieve album")

		id, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetAlbumHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		l.Debug().Msgf("GetAlbumHandler: Retrieving album with ID %d", id)

		album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: id})
		if err != nil {
			l.Err(err).Msgf("GetAlbumHandler: Failed to retrieve album with ID %d", id)
			utils.WriteError(w, "album with specified id could not be found", http.StatusNotFound)
			return
		}

		l.Debug().Msgf("GetAlbumHandler: Successfully retrieved album with ID %d", id)
		utils.WriteJSON(w, http.StatusOK, album)
	}
}

// GetAlbumAliasesHandler retrieves all aliases for a given album.
func GetAlbumAliasesHandler(store db.AlbumStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetAlbumAliasesHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		aliases, err := store.GetAllAlbumAliases(ctx, albumID)
		if err != nil {
			l.Err(err).Msg("GetAlbumAliasesHandler: Failed to get album aliases")
			utils.WriteError(w, "failed to retrieve aliases", http.StatusInternalServerError)
			return
		}

		utils.WriteJSON(w, http.StatusOK, aliases)
	}
}

// GetArtistsForAlbumHandler retrieves all artists for a given album.
func GetArtistsForAlbumHandler(store db.ArtistStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistsForAlbumHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		artists, err := store.GetArtistsForAlbum(ctx, albumID)
		if err != nil {
			l.Err(err).Msg("GetArtistsForAlbumHandler: Failed to retrieve artists")
			utils.WriteError(w, "failed to retrieve artists", http.StatusInternalServerError)
			return
		}

		utils.WriteJSON(w, http.StatusOK, artists)
	}
}

// GetAlbumInterestHandler retrieves interest data for a given album.
func GetAlbumInterestHandler(store db.ListenStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetAlbumInterestHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		buckets, err := strconv.Atoi(r.URL.Query().Get("buckets"))
		if err != nil {
			l.Debug().Msg("GetAlbumInterestHandler: Buckets is not an integer")
			utils.WriteError(w, "parameter 'buckets' must be an integer", http.StatusBadRequest)
			return
		}

		interest, err := store.GetInterest(ctx, db.GetInterestOpts{
			AlbumID: albumID,
			Buckets: buckets,
		})
		if err != nil {
			l.Err(err).Msg("GetAlbumInterestHandler: Failed to query interest")
			utils.WriteError(w, "failed to retrieve interest: "+err.Error(), http.StatusInternalServerError)
			return
		}

		utils.WriteJSON(w, http.StatusOK, interest)
	}
}

func fetchAndSaveAlbumInfo(
	ctx context.Context,
	store db.AlbumStore,
	mbzc mbz.MusicBrainzCaller,
	album *models.Album,
) (*models.AlbumInfo, error) {
	mbzInfo, err := mbzc.GetAlbumInfo(ctx, *album.MbzID)
	if err != nil {
		return nil, err
	}

	mbzID := *album.MbzID
	secondaryTypes := mbzInfo.SecondaryTypes
	if secondaryTypes == nil {
		secondaryTypes = []string{}
	}
	genres := mbzInfo.Genres
	if genres == nil {
		genres = []string{}
	}
	info := &models.AlbumInfo{
		AlbumID:          album.ID,
		MbzID:            &mbzID,
		ReleaseGroupID:   mbzInfo.ReleaseGroupID,
		PrimaryType:      mbzInfo.PrimaryType,
		SecondaryTypes:   secondaryTypes,
		FirstReleaseDate: mbzInfo.FirstReleaseDate,
		ReleaseDate:      mbzInfo.ReleaseDate,
		Country:          mbzInfo.Country,
		Status:           mbzInfo.Status,
		Label:            mbzInfo.Label,
		CatalogNumber:    mbzInfo.CatalogNumber,
		Barcode:          mbzInfo.Barcode,
		Disambiguation:   mbzInfo.Disambiguation,
		Genres:           genres,
		Annotation:       mbzInfo.Annotation,
		Bio:              mbzInfo.Bio,
		BioURL:           mbzInfo.BioURL,
		OfficialURL:      mbzInfo.OfficialURL,
		FetchedAt:        time.Now().Unix(),
	}

	if err := store.SaveAlbumInfo(ctx, info); err != nil {
		return nil, err
	}
	return info, nil
}

// GetAlbumInfoHandler returns persisted MusicBrainz metadata/bio for an album,
// fetching and caching it on first access (or if the album's MBID changed).
func GetAlbumInfoHandler(store db.AlbumStore, mbzc mbz.MusicBrainzCaller) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: albumID})
		if err != nil {
			l.Err(err).Msgf("GetAlbumInfoHandler: Failed to retrieve album %d", albumID)
			utils.WriteError(w, "album not found", http.StatusNotFound)
			return
		}

		if album.MbzID == nil || *album.MbzID == uuid.Nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		cached, err := store.GetAlbumInfo(ctx, albumID)
		if err == nil && cached.MbzID != nil && *cached.MbzID == *album.MbzID {
			utils.WriteJSON(w, http.StatusOK, cached)
			return
		}
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			l.Err(err).Msgf("GetAlbumInfoHandler: Failed to query cached album info for %d", albumID)
			utils.WriteError(w, "failed to retrieve album info", http.StatusInternalServerError)
			return
		}

		if cfg.MusicBrainzDisabled() || mbzc == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		info, err := fetchAndSaveAlbumInfo(ctx, store, mbzc, album)
		if err != nil {
			l.Warn().Err(err).Msgf("GetAlbumInfoHandler: Failed to fetch album info from MusicBrainz for %d", albumID)
			utils.WriteError(w, "failed to fetch album info from MusicBrainz", http.StatusBadGateway)
			return
		}

		utils.WriteJSON(w, http.StatusOK, info)
	}
}

// RefreshAlbumInfoHandler forces a fresh fetch from MusicBrainz and updates the persisted record.
func RefreshAlbumInfoHandler(store db.AlbumStore, mbzc mbz.MusicBrainzCaller) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: albumID})
		if err != nil {
			l.Err(err).Msgf("RefreshAlbumInfoHandler: Failed to retrieve album %d", albumID)
			utils.WriteError(w, "album not found", http.StatusNotFound)
			return
		}

		if album.MbzID == nil || *album.MbzID == uuid.Nil {
			utils.WriteError(w, "album does not have a MusicBrainz ID", http.StatusBadRequest)
			return
		}

		if cfg.MusicBrainzDisabled() || mbzc == nil {
			utils.WriteError(w, "MusicBrainz integration is disabled", http.StatusServiceUnavailable)
			return
		}

		info, err := fetchAndSaveAlbumInfo(ctx, store, mbzc, album)
		if err != nil {
			l.Err(err).Msgf("RefreshAlbumInfoHandler: Failed to refresh album info for %d", albumID)
			utils.WriteError(w, "failed to refresh album info from MusicBrainz", http.StatusBadGateway)
			return
		}

		utils.WriteJSON(w, http.StatusOK, info)
	}
}
