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

func GetArtistHandler(store db.ArtistStore) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetArtistHandler: Received request to retrieve artist")

		id, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		l.Debug().Msgf("GetArtistHandler: Retrieving artist with ID %d", id)

		artist, err := store.GetArtist(ctx, db.GetArtistOpts{ID: id})
		if err != nil {
			l.Err(err).Msgf("GetArtistHandler: Failed to retrieve artist with ID %d", id)
			utils.WriteError(w, "artist with specified id could not be found", http.StatusNotFound)
			return
		}

		l.Debug().Msgf("GetArtistHandler: Successfully retrieved artist with ID %d", id)
		utils.WriteJSON(w, http.StatusOK, artist)
	}
}

// GetArtistAliasesHandler retrieves all aliases for a given artist.
func GetArtistAliasesHandler(store db.ArtistStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistAliasesHandler: Invalid artist id")
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		aliases, err := store.GetAllArtistAliases(ctx, artistID)
		if err != nil {
			l.Err(err).Msg("GetArtistAliasesHandler: Failed to get artist aliases")
			utils.WriteError(w, "failed to retrieve aliases", http.StatusInternalServerError)
			return
		}

		utils.WriteJSON(w, http.StatusOK, aliases)
	}
}

// GetArtistInterestHandler retrieves interest data for a given artist.
func GetArtistInterestHandler(store db.ListenStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistInterestHandler: Invalid artist id")
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		buckets, err := strconv.Atoi(r.URL.Query().Get("buckets"))
		if err != nil {
			l.Debug().Msg("GetArtistInterestHandler: Buckets is not an integer")
			utils.WriteError(w, "parameter 'buckets' must be an integer", http.StatusBadRequest)
			return
		}

		interest, err := store.GetInterest(ctx, db.GetInterestOpts{
			ArtistID: artistID,
			Buckets:  buckets,
		})
		if err != nil {
			l.Err(err).Msg("GetArtistInterestHandler: Failed to query interest")
			utils.WriteError(w, "failed to retrieve interest: "+err.Error(), http.StatusInternalServerError)
			return
		}

		utils.WriteJSON(w, http.StatusOK, interest)
	}
}

func fetchAndSaveArtistInfo(
	ctx context.Context,
	store db.ArtistStore,
	mbzc mbz.MusicBrainzCaller,
	artist *models.Artist,
) (*models.ArtistInfo, error) {
	mbzInfo, err := mbzc.GetArtistInfo(ctx, *artist.MbzID)
	if err != nil {
		return nil, err
	}

	mbzID := *artist.MbzID
	genres := mbzInfo.Genres
	if genres == nil {
		genres = []string{}
	}
	info := &models.ArtistInfo{
		ArtistID:       artist.ID,
		MbzID:          &mbzID,
		Type:           mbzInfo.Type,
		Gender:         mbzInfo.Gender,
		Disambiguation: mbzInfo.Disambiguation,
		Area:           mbzInfo.Area,
		BeginArea:      mbzInfo.BeginArea,
		LifeSpanBegin:  mbzInfo.LifeSpanBegin,
		LifeSpanEnd:    mbzInfo.LifeSpanEnd,
		LifeSpanEnded:  mbzInfo.LifeSpanEnded,
		Genres:         genres,
		Annotation:     mbzInfo.Annotation,
		Bio:            mbzInfo.Bio,
		BioURL:         mbzInfo.BioURL,
		OfficialURL:    mbzInfo.OfficialURL,
		FetchedAt:      time.Now().Unix(),
	}

	if err := store.SaveArtistInfo(ctx, info); err != nil {
		return nil, err
	}
	return info, nil
}

// GetArtistInfoHandler returns persisted MusicBrainz metadata/bio for an artist,
// fetching and caching it on first access (or if the artist's MBID changed).
func GetArtistInfoHandler(store db.ArtistStore, mbzc mbz.MusicBrainzCaller) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		artist, err := store.GetArtist(ctx, db.GetArtistOpts{ID: artistID})
		if err != nil {
			l.Err(err).Msgf("GetArtistInfoHandler: Failed to retrieve artist %d", artistID)
			utils.WriteError(w, "artist not found", http.StatusNotFound)
			return
		}

		if artist.MbzID == nil || *artist.MbzID == uuid.Nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		cached, err := store.GetArtistInfo(ctx, artistID)
		if err == nil && cached.MbzID != nil && *cached.MbzID == *artist.MbzID {
			utils.WriteJSON(w, http.StatusOK, cached)
			return
		}
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			l.Err(err).Msgf("GetArtistInfoHandler: Failed to query cached artist info for %d", artistID)
			utils.WriteError(w, "failed to retrieve artist info", http.StatusInternalServerError)
			return
		}

		if cfg.MusicBrainzDisabled() || mbzc == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		info, err := fetchAndSaveArtistInfo(ctx, store, mbzc, artist)
		if err != nil {
			l.Warn().Err(err).Msgf("GetArtistInfoHandler: Failed to fetch artist info from MusicBrainz for %d", artistID)
			utils.WriteError(w, "failed to fetch artist info from MusicBrainz", http.StatusBadGateway)
			return
		}

		utils.WriteJSON(w, http.StatusOK, info)
	}
}

// RefreshArtistInfoHandler forces a fresh fetch from MusicBrainz and updates the persisted record.
func RefreshArtistInfoHandler(store db.ArtistStore, mbzc mbz.MusicBrainzCaller) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		artist, err := store.GetArtist(ctx, db.GetArtistOpts{ID: artistID})
		if err != nil {
			l.Err(err).Msgf("RefreshArtistInfoHandler: Failed to retrieve artist %d", artistID)
			utils.WriteError(w, "artist not found", http.StatusNotFound)
			return
		}

		if artist.MbzID == nil || *artist.MbzID == uuid.Nil {
			utils.WriteError(w, "artist does not have a MusicBrainz ID", http.StatusBadRequest)
			return
		}

		if cfg.MusicBrainzDisabled() || mbzc == nil {
			utils.WriteError(w, "MusicBrainz integration is disabled", http.StatusServiceUnavailable)
			return
		}

		info, err := fetchAndSaveArtistInfo(ctx, store, mbzc, artist)
		if err != nil {
			l.Err(err).Msgf("RefreshArtistInfoHandler: Failed to refresh artist info for %d", artistID)
			utils.WriteError(w, "failed to refresh artist info from MusicBrainz", http.StatusBadGateway)
			return
		}

		utils.WriteJSON(w, http.StatusOK, info)
	}
}
