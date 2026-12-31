/**
 * The error a query should surface, or null when its cached data is shown
 * instead.
 *
 * react-query keeps `data` when a refetch fails: the cache still holds the
 * last good answer. Surfacing the error anyway would hide those rows behind
 * "Couldn't load …", making the UI look emptier than the cache actually is —
 * exactly what happens while the connectivity banner is retrying and every
 * refetch fails. The error only matters when there is nothing to render: the
 * first fetch failed, or the entry was never loaded.
 *
 * The global banner (or the guard's own retry screen) still reports the
 * outage, so nothing is swallowed silently.
 */
export function queryError<T>(
  data: T | undefined,
  error: Error | null,
): Error | null {
  return data === undefined ? error : null;
}
