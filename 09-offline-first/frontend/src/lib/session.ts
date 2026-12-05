// Session knowledge for the bootstrap.
//
// A 401 is reported by the browser console as an ERROR even when it is
// the completely normal answer to "is anybody logged in?". Every logged
// out visit to /login or /register used to fire POST /auth/refresh 401
// and GET /auth/me 401 for nothing. The SPA avoids that by knowing the
// session state BEFORE asking:
//
//  - a "dead" flag in localStorage, written when the SERVER confirmed
//    there is no session (JSON 401 from refresh, or a logout) and
//    dropped when a login/register/refresh succeeds. localStorage (not
//    sessionStorage) on purpose: it is shared across tabs, exactly like
//    the HttpOnly refresh cookie — logging out in one tab must silence
//    the bootstrap of every other tab too;
//  - a JS-readable companion cookie ("session_hint") set by the server
//    next to the HttpOnly refresh cookie. It is what makes even the
//    FIRST visit of a brand new browser silent: no flag yet, but also
//    no hint → there is no session, do not ask.
//
// localStorage and document.cookie are best-effort: when either is
// unavailable (private mode, storage blocked) the code falls back to the
// old behaviour of asking the server, which is correct, just noisier.
const STORAGE_KEY = "auth.session";
// The hint cookie name is stack-specific: the dev and prod stacks share
// the host (cookies ignore ports), so each stack must read only the hint
// it set itself — backend-dev uses session_hint_dev (.env.dev), the
// production backend session_hint. The name arrives as a Vite env var at
// build/dev time and falls back to the production name, which is what the
// nginx image build and the test runner (mode "test") get.
export const SESSION_HINT_COOKIE =
  import.meta.env.VITE_SESSION_HINT_NAME || "session_hint";

type SessionState = "alive" | "dead" | null;

function storage(): Storage | null {
  try {
    return typeof localStorage !== "undefined" ? localStorage : null;
  } catch {
    return null;
  }
}

function readState(): SessionState {
  try {
    const v = storage()?.getItem(STORAGE_KEY);
    return v === "alive" || v === "dead" ? v : null;
  } catch {
    return null;
  }
}

function writeState(state: SessionState): void {
  try {
    const s = storage();
    if (!s) return;
    if (state === null) s.removeItem(STORAGE_KEY);
    else s.setItem(STORAGE_KEY, state);
  } catch {
    /* ignore: worst case we ask again */
  }
}

/** The JS-readable cookie the server sends alongside the refresh one. */
function hasSessionHint(): boolean {
  try {
    if (typeof document === "undefined") return false;
    return document.cookie
      .split("; ")
      .some((pair) => pair.startsWith(`${SESSION_HINT_COOKIE}=`));
  } catch {
    return false;
  }
}

/** The server confirmed there is no session: remember it. */
export function markNoSession(): void {
  writeState("dead");
}

/** A login/register/refresh succeeded: there IS a session again. */
export function markSessionAlive(): void {
  writeState("alive");
}

/**
 * True when the bootstrap must not touch the network at all (no
 * refresh, no /auth/me → zero requests, zero console errors):
 *
 *  - "dead": the server already said so in this browser;
 *  - no verdict yet AND no hint cookie: nobody ever logged in here (or
 *    the cookie is gone) — asking would only produce two 401s.
 *
 * "alive" always wins over the hint: the flag is a fresher verdict
 * written by the very last successful auth call.
 */
export function isKnownLoggedOut(): boolean {
  const state = readState();
  if (state === "alive") return false;
  if (state === "dead") return true;
  return !hasSessionHint();
}
