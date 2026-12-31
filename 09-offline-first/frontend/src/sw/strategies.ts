// The three strategies of the app's Service Worker. Each receives its
// dependencies (fetch + the two caches) so every decision is unit
// testable without a worker: sw.ts is the only file that touches real
// Service Worker globals.
//
// The rule behind all three: the network is the truth when it answers,
// the Cache API is the offline fallback, and a failed or non-200 answer
// never becomes the fallback (a saved 404 or error page would outlive
// the failure that produced it). The one nuance: an answer from the
// PROXY that says it could not reach the backend (500/502/503/504) is
// not an answer from the network's point of view — see handleApiRead.

import { API_SOURCE_HEADER, isGatewayFailure } from "@/lib/offlineCache";

export interface CacheLike {
  match(
    request: RequestInfo | URL,
    options?: { ignoreVary?: boolean },
  ): Promise<Response | undefined>;
  put(request: RequestInfo | URL, response: Response): Promise<void>;
}

export interface SwDeps {
  fetch: (request: Request) => Promise<Response>;
  /** Versioned cache with index.html + every built asset (written by install). */
  shell: CacheLike;
  /** Answers of successful GET /api/* calls. */
  api: CacheLike;
}

/** The offline fallback of a navigation: the shell precached on install. */
const INDEX_HTML = "/index.html";

/**
 * Stores a copy of a 200 answer. Failures (quota, a response type the
 * Cache API refuses) are swallowed: the live answer the page just
 * received matters more than the offline copy of the next visit.
 */
async function safePut(
  cache: CacheLike,
  request: RequestInfo | URL,
  stored: Response,
): Promise<void> {
  try {
    await cache.put(request, stored);
  } catch {
    /* best-effort */
  }
}

/**
 * Navigations: network first so a deploy is picked up immediately;
 * offline the precached index.html answers for every route (SPA
 * fallback). The network answer is deliberately NOT stored — a 200 from
 * the reverse proxy can be its challenge page, and only the install
 * precache is trusted as "the shell".
 */
export async function handleNavigation(
  request: Request,
  deps: SwDeps,
): Promise<Response> {
  try {
    return await deps.fetch(request);
  } catch (error) {
    const cached = await deps.shell.match(INDEX_HTML, { ignoreVary: true });
    // Nothing cached means the first install never finished: rethrow and
    // the browser shows its own offline page.
    if (cached) return cached;
    throw error;
  }
}

/**
 * Static assets: cache first. Their filenames carry the content hash,
 * so a hit is byte-identical to what the network would answer and a
 * revalidation would only cost a round trip on every load.
 */
export async function handleAsset(
  request: Request,
  deps: SwDeps,
): Promise<Response> {
  const cached = await deps.shell.match(request, { ignoreVary: true });
  if (cached) return cached;

  const response = await deps.fetch(request);
  // Only a complete 200 is worth saving: a 404 must stay a 404 on the
  // next offline load, and 206/204 responses are refused by cache.put.
  if (response.status === 200) {
    await safePut(deps.shell, request, response.clone());
  }
  return response;
}

/**
 * The saved copy of a read, if there is one: the offline fallback.
 * Keyed by URL only (the Cache API ignores headers unless the answer
 * declares a Vary), which is why login/logout clear the whole cache.
 */
async function savedAnswer(
  deps: SwDeps,
  request: Request,
): Promise<Response | undefined> {
  return deps.api.match(request, { ignoreVary: true });
}

/**
 * API reads: network first (the backend already has its own 30s
 * cache-aside, so a saved answer would only add staleness while online),
 * saved answer as the offline fallback.
 *
 * Two different events lead to the same verdict — the backend did not
 * answer, so the saved copy is the truth: `fetch` rejecting (the network
 * is down) and a gateway failure (the network is up but the proxy in
 * front of the backend answers 500/502/503/504 because the backend
 * container is down). Without the second case, stopping the backend
 * would break every read even though the answers are already on disk.
 *
 * The stored copy is marked with X-API-Source: cache — api.ts reads that
 * header to report "the answer came from the cache", which is how the UI
 * can tell saved data from fresh data. The network answer returned to
 * the page never carries the header.
 */
export async function handleApiRead(
  request: Request,
  deps: SwDeps,
): Promise<Response> {
  let response: Response;
  try {
    response = await deps.fetch(request);
  } catch (error) {
    // The network did not answer: the saved copy (if any) is the truth.
    const cached = await savedAnswer(deps, request);
    if (cached) return cached;
    // No fallback: rethrow and apiFetch normalizes it into
    // ApiError.network (banner + "unable to reach the server").
    throw error;
  }

  // The proxy answered but the backend did not: a gateway failure is not
  // an answer from the API, so it never becomes the fallback (and is
  // never stored) — it only decides whether the saved copy can speak.
  if (isGatewayFailure(response.status)) {
    const cached = await savedAnswer(deps, request);
    if (cached) return cached;
    // Nothing saved: the 5xx reaches the page, which reports the API as
    // unreachable (api:unreachable → connection banner, and the friendly
    // "server temporarily unavailable" message from errors.ts).
    return response;
  }

  if (response.status === 200) {
    const headers = new Headers(response.headers);
    // A saved answer must never re-play a Set-Cookie on a later
    // offline read (the Cache API would hand it back as if the server
    // had just set it).
    headers.delete("Set-Cookie");
    // The body is buffered because the stored Response is built fresh:
    // mutating the original headers could reach the page's copy too.
    const body = await response.clone().arrayBuffer();
    headers.set(API_SOURCE_HEADER, "cache");
    await safePut(
      deps.api,
      request,
      new Response(body, {
        status: response.status,
        statusText: response.statusText,
        headers,
      }),
    );
  }
  return response;
}
