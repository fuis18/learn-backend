import { isKnownLoggedOut, markNoSession, markSessionAlive } from "./session";

export const AUTH_UNAUTHORIZED_EVENT = "auth:unauthorized";
/** A request could not reach the API (offline, DNS, proxy without upstream). */
export const API_UNREACHABLE_EVENT = "api:unreachable";
/** The API answered, even if the answer was an error status. */
export const API_REACHABLE_EVENT = "api:reachable";

export type ApiErrorKind = "http" | "network" | "parse";

const NETWORK_ERROR_MESSAGE =
  "Unable to reach the server. Check your connection and try again.";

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

  constructor(message: string, status: number, kind: ApiErrorKind = "http") {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.kind = kind;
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
  let alreadyRefreshed = false;
  if (path === "/auth/me" && !getAccessToken()) {
    if (isKnownLoggedOut()) {
      // Nothing to ask: /auth/me means "the current user" and there is
      // none. Zero requests → zero console errors on /login, /register.
      return null as unknown as T;
    }
    const outcome = await refreshAccessToken();
    alreadyRefreshed = true;
    if (outcome.status === "failed") {
      // Could not determine the session state: surface the failure
      // without firing auth:unauthorized (see below).
      emit(
        outcome.error.isNetworkError || outcome.error.status >= 500
          ? API_UNREACHABLE_EVENT
          : API_REACHABLE_EVENT,
      );
      throw outcome.error;
    }
    if (outcome.status === "expired") {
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
    // error, not a dead session.
    if (res.status === 401 && canSilentRefresh(path)) {
      emit(AUTH_UNAUTHORIZED_EVENT);
    }

    const body = (await res.json().catch(() => null)) as {
      error?: string;
    } | null;
    throw new ApiError(body?.error ?? `HTTP ${res.status}`, res.status);
  }

  emit(API_REACHABLE_EVENT);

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
