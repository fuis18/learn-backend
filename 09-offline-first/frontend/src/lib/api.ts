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
// the same promise.
let refreshInFlight: Promise<string | null> | null = null;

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
async function refreshAccessToken(): Promise<string | null> {
  if (refreshInFlight) return refreshInFlight;
  refreshInFlight = (async () => {
    try {
      const res = await fetch("/api/auth/refresh", {
        method: "POST",
        credentials: "same-origin",
        headers: { Accept: "application/json" },
      });
      if (!res.ok) {
        clearAccessToken();
        return null;
      }
      const body = (await res.json()) as {
        access_token: string;
        expires_in: number;
      };
      setAccessToken(body.access_token, body.expires_in);
      return body.access_token;
    } catch {
      clearAccessToken();
      return null;
    } finally {
      refreshInFlight = null;
    }
  })();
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

  // First attempt with the current access token (or no Authorization
  // header if the SPA just loaded and the in-memory store is empty).
  // doFetch normalises a network failure into ApiError.network and
  // emits API_UNREACHABLE_EVENT before throwing.
  let res = await doFetch(getAccessToken());

  // 401 on an endpoint that can mean "expired access token": try ONE
  // silent refresh and replay the original request. If the refresh
  // fails, the user is sent to /login. Endpoints whose 401 is a final
  // answer (login/register/logout/refresh) are excluded so a bad form
  // submission does not become a refresh attempt.
  if (res.status === 401 && canSilentRefresh(path)) {
    const fresh = await refreshAccessToken();
    if (fresh) {
      res = await doFetch(fresh);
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
