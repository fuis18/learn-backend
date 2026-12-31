import { isKnownLoggedOut, markNoSession, markSessionAlive } from "./session";
import { API_SOURCE_HEADER, isGatewayFailure } from "./offlineCache";

export const AUTH_UNAUTHORIZED_EVENT = "auth:unauthorized";
/** A request could not reach the API (offline, DNS, proxy without upstream). */
export const API_UNREACHABLE_EVENT = "api:unreachable";
/** The API answered, even if the answer was an error status. */
export const API_REACHABLE_EVENT = "api:reachable";
/** A successful answer arrived, with where it came from (network or cache). */
export const API_RESPONSE_EVENT = "api:response";

export type ApiErrorKind = "http" | "network" | "parse" | "offline";

/** Where a successful response came from: the network or the SW cache. */
export type ApiSource = "network" | "cache";

export interface ApiResponseDetail {
  path: string;
  method: string;
  status: number;
  source: ApiSource;
}

export type QueryKey = readonly unknown[];

export type MutationMethod = "POST" | "PUT" | "PATCH" | "DELETE";

type Invalidator = (keys: readonly QueryKey[]) => Promise<unknown> | unknown;

// Wired once from main.tsx so this module does not import a QueryClient
// (and stays unit-testable in isolation).
let invalidateKeys: Invalidator = () => {};

/**
 * Wire the api layer to the query cache. Every mutation declared with
 * apiMutation calls this after a successful response, so the decision of
 * what to invalidate lives in the data layer, never in components.
 */
export function configureInvalidation(invalidator: Invalidator) {
  invalidateKeys = invalidator;
}

const NETWORK_ERROR_MESSAGE =
  "Unable to reach the server. Check your connection and try again.";

// Thrown by apiMutation's fast-fail: the browser already reports no
// network, so the request is doomed and never leaves the page.
const OFFLINE_ERROR_MESSAGE =
  "You're offline. This change was not sent.";

// Module-level guard so a refreshing request does not trigger a second
// refresh while the first one is in flight. Concurrent 401s all wait on
// the same promise. (This only covers ONE tab: the cross-tab case is
// handled by the Web Lock below.)
let refreshInFlight: Promise<RefreshOutcome> | null = null;

// Web Lock name serialising the silent refresh ACROSS tabs. Two tabs
// refreshing at the same time present the same cookie: the first one
// rotates it, the second gets a 401 and its response DELETES the cookie
// the first tab just received, killing the session for both.
const REFRESH_LOCK = "auth-refresh";

export class ApiError extends Error {
  readonly status: number;
  readonly kind: ApiErrorKind;
  /**
   * True for a 401 that arrived while the session could NOT be verified
   * (the refresh that would prove it never reached the server): "session
   * over" and "connection broken" look identical here. Callers must
   * propagate it as an error — the guard then shows its retry screen —
   * instead of reading it as "logged out" and redirecting to /login.
   */
  readonly unverified: boolean;

  constructor(
    message: string,
    status: number,
    kind: ApiErrorKind = "http",
    unverified = false,
  ) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.kind = kind;
    this.unverified = unverified;
  }

  /** `fetch` itself rejected: the request never reached the server. */
  static network() {
    return new ApiError(NETWORK_ERROR_MESSAGE, 0, "network");
  }

  get isNetworkError() {
    return this.kind === "network";
  }
}

function emit(eventName: string) {
  if (typeof window !== "undefined") {
    window.dispatchEvent(new Event(eventName));
  }
}

function emitResponse(detail: ApiResponseDetail) {
  if (typeof window !== "undefined") {
    window.dispatchEvent(
      new CustomEvent<ApiResponseDetail>(API_RESPONSE_EVENT, { detail }),
    );
  }
}

// Injects the Authorization header when an access token is present. Kept
// in a separate function so the test suite can swap it.
let getAccessToken: () => string | null = () => null;
let setAccessToken: (token: string, expiresInSec: number) => void = () => {};
let clearAccessToken: () => void = () => {};

/**
 * Wire the api layer to the in-memory token store. Called once from
 * main.tsx so api.ts does not import the store directly (and stays
 * testable in isolation).
 */
export function configureAuth(opts: {
  getAccessToken: () => string | null;
  setAccessToken: (token: string, expiresInSec: number) => void;
  clearAccessToken: () => void;
}) {
  getAccessToken = opts.getAccessToken;
  setAccessToken = opts.setAccessToken;
  clearAccessToken = opts.clearAccessToken;
}

// Endpoints whose 401 is a final answer, not an expired token: a failed
// login, register or logout must not trigger a silent refresh (it would
// clear a perfectly valid session and fire auth:unauthorized for what is
// really just a form error).
//
// /auth/me is deliberately NOT in this list. It is the bootstrap call
// issued on every page load (there is no access token in memory yet) and
// its 401 is exactly what the refresh flow exists for: without it the
// SPA would bounce the user to /login on every reload.
const NO_SILENT_REFRESH = new Set([
  "/auth/login",
  "/auth/register",
  "/auth/logout",
  "/auth/refresh",
]);

/** Whether a 401 on this endpoint is worth a silent refresh + retry. */
const canSilentRefresh = (path: string) => !NO_SILENT_REFRESH.has(path);

// Internal refresh endpoint. Cannot go through apiFetch (it would loop).
//
// The outcome is deliberately three-valued: "the session is over" must
// NOT be conflated with "I could not tell", because treating an
// uninterpretable answer (the HTML challenge page of the reverse proxy,
// a 5xx during a restart, a dropped connection) as a dead session is
// what used to bounce a perfectly logged-in user to /login.
type RefreshOutcome =
  /** A fresh access token was stored: replay the original request. */
  | { status: "ok"; token: string }
  /** The refresh endpoint answered 401 with a JSON body: session over. */
  | { status: "expired" }
  /** The answer could not be interpreted: session state UNKNOWN. */
  | { status: "failed"; error: ApiError };

async function doRefresh(): Promise<RefreshOutcome> {
  let res: Response;
  try {
    res = await fetch("/api/auth/refresh", {
      method: "POST",
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
  } catch {
    // `fetch` rejected: the server never answered. That says nothing
    // about the session, so the access token is kept.
    return { status: "failed", error: ApiError.network() };
  }

  // The backend always answers JSON. HTML here means a proxy answered
  // instead (the PoW challenge page comes back as 200, or as 401 on some
  // versions): the session is NOT dead, we just could not refresh it.
  const isJSON = (res.headers.get("content-type") ?? "").includes(
    "application/json",
  );

  if (res.status === 401 && isJSON) {
    // A real 401 from the refresh endpoint: no valid cookie (missing,
    // expired or revoked). The session is over — remember it so the
    // next page load does not ask again (and logs two console errors).
    clearAccessToken();
    markNoSession();
    return { status: "expired" };
  }

  // The proxy answered but the backend did not (nginx: 502 while the
  // backend container is down, vite's proxy: 500 on ECONNREFUSED). That
  // says NOTHING about the session — exactly like a rejected fetch — so
  // it is reported as a network failure: the bootstrap then keeps going
  // to /auth/me, which the Service Worker can answer from its cache.
  // (Without this, a reload with the backend down landed on the retry
  // screen instead of inside the app.)
  if (isGatewayFailure(res.status)) {
    return {
      status: "failed",
      error: new ApiError(NETWORK_ERROR_MESSAGE, res.status, "network"),
    };
  }

  if (!res.ok || !isJSON) {
    return { status: "failed", error: await refreshError(res) };
  }

  try {
    const body = (await res.json()) as {
      access_token?: string;
      expires_in?: number;
    };
    if (!body.access_token || typeof body.expires_in !== "number") {
      return {
        status: "failed",
        error: new ApiError(
          "The server returned an invalid response. Please try again.",
          res.status,
          "parse",
        ),
      };
    }
    setAccessToken(body.access_token, body.expires_in);
    // There is a live session again: record the verdict so the next
    // bootstrap does not treat this browser as logged out.
    markSessionAlive();
    return { status: "ok", token: body.access_token };
  } catch {
    return {
      status: "failed",
      error: new ApiError(
        "The server returned an invalid response. Please try again.",
        res.status,
        "parse",
      ),
    };
  }
}

/** Builds the error for a refresh answer that could not be used. */
async function refreshError(res: Response): Promise<ApiError> {
  const body = (await res.json().catch(() => null)) as {
    error?: string;
  } | null;
  if (body?.error) return new ApiError(body.error, res.status);
  if (res.status >= 500) return new ApiError(`HTTP ${res.status}`, res.status);
  return new ApiError(
    "The server returned an invalid response. Please try again.",
    res.status,
    "parse",
  );
}

function refreshAccessToken(): Promise<RefreshOutcome> {
  if (refreshInFlight) return refreshInFlight;

  // Cross-tab single flight: the Web Locks API makes only ONE tab rotate
  // the cookie at a time; the others wait and then refresh with the
  // already-rotated cookie instead of presenting a stale one. Browsers
  // without Locks fall back to the per-tab guard above.
  const locks =
    typeof navigator !== "undefined" && navigator.locks
      ? navigator.locks
      : null;
  const start = (): Promise<RefreshOutcome> =>
    locks
      ? (locks.request(REFRESH_LOCK, () => doRefresh()) as Promise<RefreshOutcome>)
      : doRefresh();

  refreshInFlight = start().finally(() => {
    refreshInFlight = null;
  });
  return refreshInFlight;
}

export async function apiFetch<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  // Build the headers once so the retry reuses the same body and method.
  const buildHeaders = (token: string | null) => ({
    Accept: "application/json",
    ...(options.body ? { "Content-Type": "application/json" } : {}),
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
    ...options.headers,
  });

  const doFetch = async (token: string | null): Promise<Response> => {
    try {
      return await fetch(`/api${path}`, {
        ...options,
        credentials: "same-origin",
        headers: buildHeaders(token),
      });
    } catch {
      // `fetch` only rejects for network-level failures (offline, DNS, a
      // proxy without an upstream...). Normalize them so callers never
      // have to read the browser-specific "Failed to fetch" text.
      emit(API_UNREACHABLE_EVENT);
      throw ApiError.network();
    }
  };

  // Bootstrap: a fresh page load has NO access token in memory, so
  // /auth/me would answer 401 by design and only then trigger the silent
  // refresh. Refreshing FIRST removes that expected 401 — it lands in the
  // browser console as an error even though nothing is wrong — and saves
  // a round-trip (refresh → me instead of me401 → refresh → me). Only
  // /auth/me does this: it is the one call issued before the auth guard
  // has rendered anything, so it is the only one that fires unauthenticated.
  //
  // Two shortcuts keep the logged-out case completely silent:
  //  - the session is ALREADY known dead (flag from a previous logout or
  //    expired refresh) → answer null without a single request;
  //  - this refresh answers 401 → the server just confirmed there is no
  //    session, so skip /auth/me too and remember it for next time.
  //
  // Offline the bootstrap keeps going instead of giving up: a refresh
  // that never reached the server proves nothing about the session, and
  // /auth/me below may be answered from the Service Worker cache — that
  // is how a logged-in user gets their app back on an offline reload
  // instead of a "couldn't verify your session" screen.
  let alreadyRefreshed = false;
  // True while /auth/me is being asked AFTER a refresh that could not
  // reach the server: any 401 that follows means "could not verify",
  // never "the session is over".
  let refreshUnverified = false;
  if (path === "/auth/me" && !getAccessToken()) {
    if (isKnownLoggedOut()) {
      // Nothing to ask: /auth/me means "the current user" and there is
      // none. Zero requests → zero console errors on /login, /register.
      return null as unknown as T;
    }
    const outcome = await refreshAccessToken();
    alreadyRefreshed = true;
    if (outcome.status === "failed") {
      if (!outcome.error.isNetworkError) {
        // Could not interpret the answer (proxy challenge page, 5xx
        // during a restart, invalid body): surface the failure without
        // firing auth:unauthorized (see below).
        emit(
          outcome.error.status >= 500
            ? API_UNREACHABLE_EVENT
            : API_REACHABLE_EVENT,
        );
        throw outcome.error;
      }
      // `fetch` rejected: the server was never asked, so nothing here
      // says the session is over. Do NOT throw — continue to /auth/me,
      // which the Service Worker can answer from the cache. The outage
      // itself is reported so the connectivity banner can react.
      refreshUnverified = true;
      emit(API_UNREACHABLE_EVENT);
    } else if (outcome.status === "expired") {
      // doRefresh already stored the flag. Tell the guards the session
      // is gone (same effect as the old 401 below) and skip the
      // unauthenticated /auth/me — its 401 would only add a second
      // console error to an answer we already have.
      emit(AUTH_UNAUTHORIZED_EVENT);
      return null as unknown as T;
    }
    // "ok" → the token is in memory now, the request below carries it.
  }

  // First attempt with the current access token (or no Authorization
  // header if the SPA just loaded and the in-memory store is empty).
  // doFetch normalises a network failure into ApiError.network and
  // emits API_UNREACHABLE_EVENT before throwing.
  let res = await doFetch(getAccessToken());

  // 401 on an endpoint that can mean "expired access token": try ONE
  // silent refresh and replay the original request. Only a real JSON 401
  // from the refresh endpoint ends the session (the guard then sends the
  // user to /login); an uninterpretable answer is propagated as-is.
  // Endpoints whose 401 is a final answer (login/register/logout/refresh)
  // are excluded so a bad form submission does not become a refresh
  // attempt. A bootstrap that already refreshed must not refresh again.
  if (res.status === 401 && canSilentRefresh(path) && !alreadyRefreshed) {
    const outcome = await refreshAccessToken();
    if (outcome.status === "ok") {
      res = await doFetch(outcome.token);
    } else if (outcome.status === "failed") {
      // The refresh answer could not be interpreted (proxy challenge
      // page, 5xx during a restart, connection dropped). The session is
      // neither confirmed nor dead: do NOT fire auth:unauthorized — that
      // is what used to redirect a logged-in user to /login — just
      // surface the failure.
      emit(
        outcome.error.isNetworkError || outcome.error.status >= 500
          ? API_UNREACHABLE_EVENT
          : API_REACHABLE_EVENT,
      );
      throw outcome.error;
    } else {
      emit(AUTH_UNAUTHORIZED_EVENT);
      const body = (await res.json().catch(() => null)) as {
        error?: string;
      } | null;
      throw new ApiError(body?.error ?? `HTTP ${res.status}`, res.status);
    }
  }

  if (!res.ok) {
    // 5xx may mean the backend is down (the dev proxy answers 500 and
    // nginx answers 502/503/504); the connectivity monitor confirms it
    // with /api/health before showing the banner.
    emit(res.status >= 500 ? API_UNREACHABLE_EVENT : API_REACHABLE_EVENT);

    // A protected endpoint answering 401 after the refresh attempt (or
    // when no refresh was possible) means the session is gone. The guard
    // listens for this event and sends the user back to /login. Endpoints
    // whose 401 is a final answer are excluded: a bad login is a form
    // error, not a dead session. The exception is a refresh that never
    // reached the server (refreshUnverified): the session state is
    // unknown, so no event fires and the thrown error is flagged — the
    // guard shows its retry screen instead of redirecting to /login.
    if (res.status === 401 && canSilentRefresh(path) && !refreshUnverified) {
      emit(AUTH_UNAUTHORIZED_EVENT);
    }

    const body = (await res.json().catch(() => null)) as {
      error?: string;
    } | null;
    throw new ApiError(
      body?.error ?? `HTTP ${res.status}`,
      res.status,
      "http",
      refreshUnverified,
    );
  }

  // The only point that can tell whether the answer came from the network
  // or from the Service Worker cache: the SW marks cached answers with a
  // header. Listeners (the stale indicator) read it from this event.
  const source: ApiSource =
    res.headers.get(API_SOURCE_HEADER) === "cache" ? "cache" : "network";

  // Only a real network answer proves the API is reachable. An answer
  // served from the Cache API came from storage and says nothing about
  // the network — claiming otherwise would quiet the connectivity banner
  // while the backend is still down (the /api/health heartbeat owns that
  // verdict).
  if (source === "network") {
    emit(API_REACHABLE_EVENT);
  }
  emitResponse({
    path,
    method: (options.method ?? "GET").toUpperCase(),
    status: res.status,
    source,
  });

  if (res.status === 204) {
    return undefined as T;
  }

  try {
    return (await res.json()) as T;
  } catch {
    throw new ApiError(
      "The server returned an invalid response. Please try again.",
      res.status,
      "parse",
    );
  }
}

export interface ApiMutationOptions {
  method: MutationMethod;
  /** JSON body; omitted for requests without one (DELETE, approve...). */
  body?: unknown;
  /** Query key prefixes to invalidate after a successful response. */
  invalidates?: readonly QueryKey[];
}

/**
 * Single choke point for every write (POST, PUT, PATCH, DELETE). It reuses
 * apiFetch (auth header, error handling, typing, source event) and then
 * invalidates the queries this mutation can stale. Components never call
 * invalidateQueries after a mutation: they call a feature api function that
 * declares its impact here. Phase 10's outbox can wrap this one function
 * without touching components.
 *
 * Offline it fails in 0 ms: navigator.onLine only NEGATES — when the
 * browser says there is no network the request is doomed, so it never
 * leaves the page. When it says "online" nothing is assumed: the fetch
 * inside apiFetch is the source of truth (it also catches "connected but
 * no route", which onLine cannot see).
 */
export async function apiMutation<T>(
  path: string,
  { method, body, invalidates }: ApiMutationOptions,
): Promise<T> {
  if (typeof navigator !== "undefined" && navigator.onLine === false) {
    throw new ApiError(OFFLINE_ERROR_MESSAGE, 0, "offline");
  }

  const result = await apiFetch<T>(path, {
    method,
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  });

  if (invalidates?.length) {
    await invalidateKeys(invalidates);
  }

  return result;
}
