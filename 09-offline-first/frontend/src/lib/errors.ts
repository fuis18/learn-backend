import { ApiError } from "./api";

export const ERROR_MESSAGES = {
  network:
    "Unable to reach the server. Check your connection and try again.",
  offline: "You're offline. This change was not sent.",
  server: "The server is having problems. Please try again in a moment.",
  unavailable:
    "The server is temporarily unavailable. Please try again in a moment.",
  sessionExpired: "Your session has expired. Please log in again.",
  forbidden: "You don't have permission to perform this action.",
  notFound: "The requested item could not be found.",
  fallback: "Something went wrong. Please try again.",
} as const;

export function isNetworkError(error: unknown): boolean {
  return error instanceof ApiError && error.kind === "network";
}

/** The request either never reached the server or found it unhealthy. */
export function isServerUnavailable(error: unknown): boolean {
  if (!(error instanceof ApiError)) return false;
  return (
    error.kind === "network" ||
    error.status === 502 ||
    error.status === 503 ||
    error.status === 504
  );
}

/**
 * Translates any thrown value into a message that can be shown to the user.
 * The backend already phrases 400/404/409/422 responses for humans, so those
 * are kept; infra failures get a stable, friendly message instead.
 *
 * `keepUnauthorizedMessage` is for the login form: there a 401 means "wrong
 * credentials" and the server message is the useful one, not "session
 * expired".
 */
export function getErrorMessage(
  error: unknown,
  fallback: string = ERROR_MESSAGES.fallback,
  { keepUnauthorizedMessage = false }: { keepUnauthorizedMessage?: boolean } = {},
): string {
  if (!(error instanceof ApiError)) {
    return fallback;
  }

  if (error.kind === "offline") {
    return ERROR_MESSAGES.offline;
  }

  if (error.kind === "network") {
    return ERROR_MESSAGES.network;
  }

  if (error.kind === "parse") {
    return error.message || ERROR_MESSAGES.server;
  }

  if (error.status === 502 || error.status === 503 || error.status === 504) {
    return ERROR_MESSAGES.unavailable;
  }

  if (error.status >= 500) {
    return ERROR_MESSAGES.server;
  }

  if (error.status === 401) {
    return keepUnauthorizedMessage
      ? error.message || fallback
      : ERROR_MESSAGES.sessionExpired;
  }

  if (error.status === 403) {
    return ERROR_MESSAGES.forbidden;
  }

  if (error.status === 404) {
    return ERROR_MESSAGES.notFound;
  }

  return error.message || fallback;
}
