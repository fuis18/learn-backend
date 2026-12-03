export const AUTH_UNAUTHORIZED_EVENT = "auth:unauthorized";
/** A request could not reach the API (offline, DNS, proxy without upstream). */
export const API_UNREACHABLE_EVENT = "api:unreachable";
/** The API answered, even if the answer was an error status. */
export const API_REACHABLE_EVENT = "api:reachable";

export type ApiErrorKind = "http" | "network" | "parse";

const NETWORK_ERROR_MESSAGE =
  "Unable to reach the server. Check your connection and try again.";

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

export async function apiFetch<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  let res: Response;

  try {
    res = await fetch(`/api${path}`, {
      ...options,
      // The session lives in an HttpOnly cookie: it must travel with every
      // request, including the ones made after a reload.
      credentials: "same-origin",
      headers: {
        Accept: "application/json",
        ...(options.body ? { "Content-Type": "application/json" } : {}),
        ...options.headers,
      },
    });
  } catch {
    // `fetch` only rejects for network-level failures (offline, DNS, a proxy
    // without an upstream...). Normalize them so callers never have to read
    // the browser-specific "Failed to fetch" text.
    emit(API_UNREACHABLE_EVENT);
    throw ApiError.network();
  }

  if (!res.ok) {
    // 5xx may mean the backend is down (the dev proxy answers 500 and nginx
    // answers 502/503/504); the connectivity monitor confirms it with
    // /api/health before showing the banner.
    emit(res.status >= 500 ? API_UNREACHABLE_EVENT : API_REACHABLE_EVENT);

    // A protected endpoint answering 401 means the session expired while the
    // app was open. The guard listens for this event and sends the user back
    // to /login. Auth endpoints are excluded: a bad login is a form error.
    if (res.status === 401 && !path.startsWith("/auth/")) {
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
