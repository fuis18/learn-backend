import { create } from "zustand";

/**
 * In-memory access token store.
 *
 * The access JWT is intentionally NOT persisted to localStorage: it is
 * short-lived (default 15 minutes) and the refresh token in the HttpOnly
 * cookie is what keeps the session alive across reloads. Storing the
 * access token in memory only limits the window if the SPA is compromised
 * by an XSS: the attacker can read it while the tab is open, but loses
 * access as soon as the tab closes or the token expires.
 *
 * On reload the SPA re-issues /api/auth/refresh (the cookie is sent
 * automatically: it is SameSite=Lax, scoped to /api/auth and host-only,
 * so it matches the host the SPA is served from) and refills this store
 * with a fresh access token.
 */

interface TokenState {
  token: string | null;
  expiresAt: number | null;
  setToken: (token: string, expiresInSec: number) => void;
  clear: () => void;
}

export const useTokenStore = create<TokenState>((set) => ({
  token: null,
  expiresAt: null,
  setToken: (token, expiresInSec) =>
    set({
      token,
      expiresAt: Date.now() + expiresInSec * 1000,
    }),
  clear: () => set({ token: null, expiresAt: null }),
}));

/**
 * Read the current access token without subscribing to updates. Returns
 * null when there is no token (logged out or first load before refresh).
 */
export function getAccessToken(): string | null {
  return useTokenStore.getState().token;
}
