package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/models"
	"github.com/google/uuid"
)

type AssociateTrackOpts struct {
	ArtistIDs  []int32
	AlbumID    int32
	TrackMbzID uuid.UUID
	TrackName  string
	Duration   int32
	Mbzc       mbz.MusicBrainzCaller
}

func AssociateTrack(ctx context.Context, d db.TrackStore, opts AssociateTrackOpts) (*models.Track, error) {
	l := logger.FromContext(ctx)
	if opts.TrackName == "" {
		return nil, errors.New("AssociateTrack: missing required parameter 'opts.TrackName'")
	}
	if len(opts.ArtistIDs) < 1 {
		return nil, errors.New("AssociateTrack: at least one artist id must be specified")
	}
	if opts.AlbumID == 0 {
		return nil, errors.New("AssociateTrack: release group id must be specified")
	}
	// first, try to match track Mbz ID
	if opts.TrackMbzID != uuid.Nil {
		l.Debug().Msgf("Associating track '%s' by MusicBrainz recording ID", opts.TrackName)
		return matchTrackByMbzID(ctx, d, opts)
	} else {
		l.Debug().Msgf("Associating track '%s' by title and artist", opts.TrackName)
		return matchTrackByTrackInfo(ctx, d, opts)
	}
}

// If no match is found, will call matchTrackByTitleAndArtist and associate the Mbz ID with the result
func matchTrackByMbzID(ctx context.Context, d db.TrackStore, opts AssociateTrackOpts) (*models.Track, error) {
	l := logger.FromContext(ctx)
	track, err := d.GetTrack(ctx, db.GetTrackOpts{
		MusicBrainzID: opts.TrackMbzID,
		ReleaseID: opts.AlbumID,
	})
	if err == nil {
		matches, err := trackTitleMatches(ctx, d, track, opts.TrackName)
		if err != nil {
			return nil, fmt.Errorf("matchTrackByMbzID: %w", err)
		}
		if matches {
			l.Debug().Msgf("Found track '%s' by MusicBrainz ID", track.Title)
			return track, nil
		}
		// The same recording appears more than once on this release under different titles,
		// e.g. a release containing both the stereo and mono mixes where both tracks are linked
		// to the same recording ("Purple Haze" / "Purple Haze (mono)"). These are distinct tracks.
		l.Debug().Msgf("Track '%s' found by MusicBrainz ID, but title '%s' does not match; treating as a distinct track",
			track.Title, opts.TrackName)
		return matchSameRecordingDifferentTitle(ctx, d, opts)
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, fmt.Errorf("matchTrackByMbzID: %w", err)
	} else {
		l.Debug().Msgf("Track '%s' could not be found by MusicBrainz ID", opts.TrackName)
		track, err := matchTrackByTrackInfo(ctx, d, opts)
		if err != nil {
			return nil, fmt.Errorf("matchTrackByMbzID: %w", err)
		}
		if track.MbzID == nil || *track.MbzID == uuid.Nil {
			available, err := recordingMbzIDAvailable(ctx, d, opts.TrackMbzID)
			if err != nil {
				return nil, fmt.Errorf("matchTrackByMbzID: %w", err)
			}
			if !available {
				// MusicBrainz ID already belongs to another track (e.g. on another release),
				// and musicbrainz_id is UNIQUE, so leave this track without one.
				l.Debug().Msgf("MusicBrainz ID %s is already used by another track, not updating track '%s'",
					opts.TrackMbzID, track.Title)
				return track, nil
			}
			l.Debug().Msgf("Updating track '%s' with MusicBrainz ID %s", opts.TrackName, opts.TrackMbzID)
			err = d.UpdateTrack(ctx, db.UpdateTrackOpts{
				ID:            track.ID,
				MusicBrainzID: opts.TrackMbzID,
			})
			if err != nil {
				l.Err(err).Msg("matchArtistsByMBIDMappings: failed to update track with MusicBrainz ID")
				return nil, fmt.Errorf("matchArtistsByMBIDMappings: %w", err)
			}
			l.Debug().Msgf("Updated track '%s' with MusicBrainz ID", track.Title)
		}
		
		track.MbzID = &opts.TrackMbzID
		return track, nil
	}
}

func matchTrackByTrackInfo(ctx context.Context, d db.TrackStore, opts AssociateTrackOpts) (*models.Track, error) {
	l := logger.FromContext(ctx)
	// try provided track title
	track, err := d.GetTrack(ctx, db.GetTrackOpts{
		Title:     opts.TrackName,
		ReleaseID: opts.AlbumID,
		ArtistIDs: opts.ArtistIDs,
	})
	if err == nil {
		if opts.TrackMbzID == uuid.Nil || track.MbzID == nil || *track.MbzID == uuid.Nil || *track.MbzID == opts.TrackMbzID {
			l.Debug().Msgf("Track '%s' found by title, release and artist match", track.Title)
			return track, nil
		}

		// These are two distinct recordings sharing same title, fall through to create a new track
		l.Debug().Msgf("Track '%s' has a different MusicBrainz ID (%s != %s)",
			track.Title, track.MbzID.String(), opts.TrackMbzID.String())
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, fmt.Errorf("matchTrackByTrackInfo: %w", err)
	}

	if opts.TrackMbzID != uuid.Nil {
		mbzTrack, err := opts.Mbzc.GetTrack(ctx, opts.TrackMbzID)
		if err == nil {
			track, err := d.GetTrack(ctx, db.GetTrackOpts{
				Title:     mbzTrack.Title,
				ReleaseID: opts.AlbumID,
				ArtistIDs: opts.ArtistIDs,
			})
			if err == nil {
				if track.MbzID == nil || *track.MbzID == uuid.Nil || *track.MbzID == opts.TrackMbzID {
					l.Debug().Msgf("Track '%s' found by MusicBrainz title, release and artist match", opts.TrackName)
					return track, nil
				}
			}
		}
	}
	l.Debug().Msgf("Track '%s' could not be found by title and artist match", opts.TrackName)
	return createTrack(ctx, d, opts)
}

// matchSameRecordingDifferentTitle handles a recording MBID that is already associated with a track
// on this release under a different title. The track is matched by its own title only, and created
// if it does not exist yet.
func matchSameRecordingDifferentTitle(ctx context.Context, d db.TrackStore, opts AssociateTrackOpts) (*models.Track, error) {
	l := logger.FromContext(ctx)
	track, err := d.GetTrack(ctx, db.GetTrackOpts{
		Title:     opts.TrackName,
		ReleaseID: opts.AlbumID,
		ArtistIDs: opts.ArtistIDs,
	})
	if err == nil {
		l.Debug().Msgf("Track '%s' found by title, release and artist match", track.Title)
		return track, nil
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, fmt.Errorf("matchSameRecordingDifferentTitle: %w", err)
	}
	// Deliberately skip the MusicBrainz recording title fallback used in matchTrackByTrackInfo:
	// it would resolve back to the track that was just ruled out.
	t, err := createTrack(ctx, d, opts)
	if err != nil {
		return nil, fmt.Errorf("matchSameRecordingDifferentTitle: %w", err)
	}
	return t, nil
}

// createTrack saves a new track. The recording MBID is only stored if no other track uses it yet,
// since tracks.musicbrainz_id is UNIQUE while the same recording can legitimately appear on several
// releases, or several times on the same release.
func createTrack(ctx context.Context, d db.TrackStore, opts AssociateTrackOpts) (*models.Track, error) {
	l := logger.FromContext(ctx)
	mbzID := opts.TrackMbzID
	if mbzID != uuid.Nil {
		available, err := recordingMbzIDAvailable(ctx, d, mbzID)
		if err != nil {
			return nil, fmt.Errorf("createTrack: %w", err)
		}
		if !available {
			l.Debug().Msgf("MusicBrainz ID %s is already used by another track, creating track '%s' without it",
				mbzID, opts.TrackName)
			mbzID = uuid.Nil
		}
	}
	t, err := d.SaveTrack(ctx, db.SaveTrackOpts{
		RecordingMbzID: mbzID,
		AlbumID:        opts.AlbumID,
		Title:          opts.TrackName,
		ArtistIDs:      opts.ArtistIDs,
		Duration:       opts.Duration,
	})
	if err != nil {
		return nil, fmt.Errorf("createTrack: %w", err)
	}
	if mbzID == uuid.Nil {
		l.Info().Msgf("Created track '%s' with title and artist", opts.TrackName)
	} else {
		l.Info().Msgf("Created track '%s' with MusicBrainz Recording ID", opts.TrackName)
	}
	return t, nil
}

// recordingMbzIDAvailable reports whether no track is associated with the given recording MBID yet.
func recordingMbzIDAvailable(ctx context.Context, d db.TrackStore, mbzID uuid.UUID) (bool, error) {
	_, err := d.GetTrack(ctx, db.GetTrackOpts{MusicBrainzID: mbzID})
	if errors.Is(err, db.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("recordingMbzIDAvailable: %w", err)
	}
	return false, nil
}

// trackTitleMatches reports whether title refers to the given track, comparing against the track's
// title and all of its aliases, ignoring case, whitespace and typographic quote differences.
func trackTitleMatches(ctx context.Context, d db.TrackStore, track *models.Track, title string) (bool, error) {
	want := normalizeTrackTitle(title)
	if normalizeTrackTitle(track.Title) == want {
		return true, nil
	}
	aliases, err := d.GetAllTrackAliases(ctx, track.ID)
	if err != nil {
		return false, fmt.Errorf("trackTitleMatches: %w", err)
	}
	for _, a := range aliases {
		if normalizeTrackTitle(a.Alias) == want {
			return true, nil
		}
	}
	return false, nil
}

var trackTitleQuoteReplacer = strings.NewReplacer(
	"\u2018", "'", "\u2019", "'", "\u201B", "'", "\u2032", "'", "`", "'", "\u00B4", "'",
	"\u201C", "\"", "\u201D", "\"", "\u201F", "\"", "\u2033", "\"",
)

func normalizeTrackTitle(s string) string {
	s = trackTitleQuoteReplacer.Replace(s)
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}
