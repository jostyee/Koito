import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ExternalLink, RefreshCw } from "lucide-react";
import { getAlbumInfo, refreshAlbumInfo, type AlbumInfo } from "api/api";
import { useAppContext } from "~/providers/AppProvider";
import { formatDateTime } from "~/tz";
import CardHeader from "./primitives/CardHeader";

interface Props {
  albumId: number;
  musicbrainzId?: string;
}

function formatReleaseType(info: AlbumInfo): string {
  const parts: string[] = [];
  if (info.primary_type) parts.push(info.primary_type);
  if (info.secondary_types && info.secondary_types.length > 0) {
    parts.push(...info.secondary_types);
  }
  return parts.join(" / ");
}

function formatReleaseDates(info: AlbumInfo): string {
  const first = info.first_release_date?.trim();
  const rel = info.release_date?.trim();
  if (first && rel && first !== rel) {
    return `${first} (Edition: ${rel})`;
  }
  return first || rel || "";
}

function formatLabel(info: AlbumInfo): string {
  const label = info.label?.trim();
  const cat = info.catalog_number?.trim();
  if (label && cat) return `${label} (${cat})`;
  return label || cat || "";
}

export default function AlbumBio({ albumId, musicbrainzId }: Props) {
  const { user } = useAppContext();
  const queryClient = useQueryClient();
  const [expanded, setExpanded] = useState(false);

  const queryKey = ["album-info", albumId, musicbrainzId];

  const {
    data: info,
    isPending,
    isError,
    error,
  } = useQuery({
    queryKey,
    queryFn: () => getAlbumInfo(albumId),
    enabled: Boolean(musicbrainzId),
    retry: false,
  });

  const refreshMutation = useMutation({
    mutationFn: () => refreshAlbumInfo(albumId),
    onSuccess: (fresh) => {
      queryClient.setQueryData(queryKey, fresh);
    },
  });

  if (!musicbrainzId) {
    return null;
  }

  const releaseType = info ? formatReleaseType(info) : "";
  const releaseDates = info ? formatReleaseDates(info) : "";
  const labelText = info ? formatLabel(info) : "";

  const metaParts: string[] = [];
  if (releaseType) metaParts.push(releaseType);
  if (releaseDates) metaParts.push(releaseDates);
  if (labelText) metaParts.push(labelText);
  if (info?.country) metaParts.push(info.country);

  const hasContent = Boolean(
    info &&
      (metaParts.length > 0 ||
        info.disambiguation ||
        (info.genres && info.genres.length > 0) ||
        info.bio ||
        info.annotation ||
        info.official_url),
  );

  const bioText = info?.bio || "";
  const isLongBio = bioText.length > 420;
  const displayedBio =
    isLongBio && !expanded ? `${bioText.slice(0, 420).trimEnd()}…` : bioText;

  return (
    <div className="max-w-[1400px]">
      <div className="flex items-center justify-between">
        <CardHeader isOffset>About</CardHeader>
        {user && (
          <button
            type="button"
            onClick={() => refreshMutation.mutate()}
            disabled={refreshMutation.isPending || isPending}
            title={
              info?.fetched_at
                ? `Refresh from MusicBrainz (last updated ${formatDateTime(new Date(info.fetched_at * 1000))})`
                : "Refresh from MusicBrainz"
            }
            className="inline-flex items-center gap-1.5 text-xs text-(--color-fg-secondary) hover:text-(--color-fg) disabled:opacity-50 px-2 py-1 rounded hover:bg-(--color-bg-secondary) transition-colors cursor-pointer"
          >
            <RefreshCw
              size={14}
              className={refreshMutation.isPending ? "animate-spin" : ""}
            />
            <span>Refresh</span>
          </button>
        )}
      </div>
      <div className="card p-5 sm:p-6 flex flex-col gap-3">
        {isPending ? (
          <p className="text-sm text-(--color-fg-secondary)">
            Loading album info from MusicBrainz…
          </p>
        ) : isError && !info ? (
          <p className="text-sm text-(--color-error)">
            {error instanceof Error
              ? error.message
              : "Failed to load album info"}
          </p>
        ) : !hasContent ? (
          <p className="text-sm text-(--color-fg-secondary)">
            No additional info available on MusicBrainz.
          </p>
        ) : (
          <>
            {(metaParts.length > 0 || info?.disambiguation) && (
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-(--color-fg-secondary)">
                {metaParts.length > 0 && <span>{metaParts.join(" · ")}</span>}
                {info?.disambiguation && (
                  <span className="italic opacity-80">
                    ({info.disambiguation})
                  </span>
                )}
              </div>
            )}

            {info?.genres && info.genres.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {info.genres.map((genre) => (
                  <span
                    key={genre}
                    className="text-xs px-2.5 py-0.5 rounded-full bg-(--color-bg-secondary) text-(--color-fg-secondary) border border-(--color-border)"
                  >
                    {genre}
                  </span>
                ))}
              </div>
            )}

            {displayedBio && (
              <div className="text-sm leading-relaxed whitespace-pre-line">
                <p>{displayedBio}</p>
                {isLongBio && (
                  <button
                    type="button"
                    onClick={() => setExpanded(!expanded)}
                    className="mt-1 text-xs text-(--color-primary) hover:underline cursor-pointer"
                  >
                    {expanded ? "Show less" : "Read more"}
                  </button>
                )}
              </div>
            )}

            {info?.annotation && info.annotation !== info.bio && (
              <p className="text-sm text-(--color-fg-secondary) leading-relaxed whitespace-pre-line">
                {info.annotation}
              </p>
            )}

            {(info?.bio_url ||
              info?.official_url ||
              info?.release_group_id ||
              info?.fetched_at) && (
              <div className="flex flex-wrap items-center justify-between gap-2 pt-1 text-xs text-(--color-fg-tertiary)">
                <div className="flex flex-wrap items-center gap-3">
                  {info?.bio_url && (
                    <a
                      href={info.bio_url}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1 hover:text-(--color-fg)"
                    >
                      Wikipedia <ExternalLink size={12} />
                    </a>
                  )}
                  {info?.official_url && (
                    <a
                      href={info.official_url}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1 hover:text-(--color-fg)"
                    >
                      Official Website <ExternalLink size={12} />
                    </a>
                  )}
                  {info?.release_group_id && (
                    <a
                      href={`https://musicbrainz.org/release-group/${info.release_group_id}`}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1 hover:text-(--color-fg)"
                    >
                      Release Group <ExternalLink size={12} />
                    </a>
                  )}
                </div>
                {info?.fetched_at ? (
                  <span>
                    Updated {formatDateTime(new Date(info.fetched_at * 1000))}
                  </span>
                ) : null}
              </div>
            )}
          </>
        )}

        {refreshMutation.isError && (
          <p className="text-xs text-(--color-error)">
            {refreshMutation.error instanceof Error
              ? refreshMutation.error.message
              : "Failed to refresh album info"}
          </p>
        )}
      </div>
    </div>
  );
}
