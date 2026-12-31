// Shared contract between the page and the Service Worker. Both sides
// import this file: the SW decides what to store with these names, and
// the page clears what the SW stored for the previous session.

/** Prefix of the versioned caches that hold the app shell. */
export const SHELL_CACHE_PREFIX = "shell-";

/**
 * Cache with the answers of successful GET /api/* calls, kept across
 * deploys on purpose (only logout/login clear it): the backend and the
 * SPA ship together, so a frontend deploy must not throw away the data
 * that makes the app readable offline.
 */
export const API_CACHE_NAME = "api-data-v1";

/**
 * Header the SW puts on the answers it serves from the Cache API.
 * api.ts reads it to report the response source (network vs cache), so
 * the UI can say "showing saved data" instead of pretending the answer
 * is fresh.
 */
export const API_SOURCE_HEADER = "X-API-Source";

/**
 * Statuses that mean "the proxy in front of the backend could not reach
 * it": nginx answers 502 when the backend container is down, and the
 * vite proxy (dev and `pnpm preview`) answers 500 on ECONNREFUSED.
 *
 * For the client these are NOT answers from the backend — the network
 * never produced a real verdict — so reads fall back to the saved copy
 * exactly as if `fetch` had rejected. Shared by the Service Worker
 * (offline fallback) and api.ts (the bootstrap refresh).
 */
export function isGatewayFailure(status: number): boolean {
  return status === 500 || status === 502 || status === 503 || status === 504;
}

/**
 * Drops the cached API answers. Called on every auth transition: the
 * cached reads belong to the session that fetched them, and the next
 * login must never see them (they are keyed by URL only, not by user).
 */
export async function clearApiDataCache(): Promise<void> {
  // jsdom (tests) and browsers without a Cache API have nothing to clear.
  if (typeof caches === "undefined") return;
  try {
    await caches.delete(API_CACHE_NAME);
  } catch {
    /* best-effort: the next auth transition tries again */
  }
}
