import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  API_REACHABLE_EVENT,
  API_RESPONSE_EVENT,
  API_UNREACHABLE_EVENT,
  AUTH_UNAUTHORIZED_EVENT,
  apiFetch,
  apiMutation,
  configureAuth,
  configureInvalidation,
  type ApiResponseDetail,
} from "./api";
import { isKnownLoggedOut, markNoSession, SESSION_HINT_COOKIE } from "./session";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  configureInvalidation(() => {});
});

beforeEach(() => {
  // Default token store: no access token. Tests that need one call
  // configureAuth again with their own getter.
  let token: string | null = null;
  configureAuth({
    getAccessToken: () => token,
    setAccessToken: (t) => {
      token = t;
    },
    clearAccessToken: () => {
      token = null;
    },
  });
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("apiFetch", () => {
  it("normalizes a network failure into an ApiError", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockRejectedValue(new TypeError("Failed to fetch")),
    );

    const listener = vi.fn();
    window.addEventListener(API_UNREACHABLE_EVENT, listener);

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      kind: "network",
      status: 0,
      message:
        "Unable to reach the server. Check your connection and try again.",
    });
    expect(listener).toHaveBeenCalledTimes(1);

    window.removeEventListener(API_UNREACHABLE_EVENT, listener);
  });

  it("emits api:unreachable when the server answers 5xx", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "down" }, 502)),
    );

    const listener = vi.fn();
    window.addEventListener(API_UNREACHABLE_EVENT, listener);

    await expect(apiFetch("/products")).rejects.toMatchObject({
      kind: "http",
      status: 502,
    });
    expect(listener).toHaveBeenCalledTimes(1);

    window.removeEventListener(API_UNREACHABLE_EVENT, listener);
  });

  it("emits api:reachable for a successful response", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse([{ id: 1 }])),
    );

    const listener = vi.fn();
    window.addEventListener(API_REACHABLE_EVENT, listener);

    await expect(apiFetch("/products")).resolves.toEqual([{ id: 1 }]);
    expect(listener).toHaveBeenCalledTimes(1);

    window.removeEventListener(API_REACHABLE_EVENT, listener);
  });

  it("rejects with a parse error when a 2xx body is not JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response("<html>not json</html>", {
          status: 200,
          headers: { "Content-Type": "text/html" },
        }),
      ),
    );

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      kind: "parse",
      status: 200,
    });
  });

  it("keeps the backend message on 4xx", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "bad request" }, 400)),
    );

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      status: 400,
      message: "bad request",
    });
  });

  it("adds Authorization: Bearer when an access token is set", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse([]));
    vi.stubGlobal("fetch", fetchMock);

    let token: string | null = "jwt-xyz";
    configureAuth({
      getAccessToken: () => token,
      setAccessToken: (t) => {
        token = t;
      },
      clearAccessToken: () => {
        token = null;
      },
    });

    await apiFetch("/products");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/products",
      expect.objectContaining({
        credentials: "same-origin",
        headers: expect.objectContaining({
          Authorization: "Bearer jwt-xyz",
        }),
      }),
    );
  });

  it("retries once after a 401 by calling /api/auth/refresh", async () => {
    let token: string | null = "expired-jwt";
    configureAuth({
      getAccessToken: () => token,
      setAccessToken: (t) => {
        token = t;
      },
      clearAccessToken: () => {
        token = null;
      },
    });

    const fetchMock = vi
      .fn()
      // First call: 401 (expired access token)
      .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
      // Second call: the silent refresh
      .mockResolvedValueOnce(
        jsonResponse({ access_token: "fresh-jwt", expires_in: 900 }),
      )
      // Third call: the retried request with the fresh token
      .mockResolvedValueOnce(jsonResponse([{ id: 1 }]));
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/products")).resolves.toEqual([{ id: 1 }]);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    // The retry must use the freshly issued access token.
    const lastCall = fetchMock.mock.calls[2];
    expect(lastCall[1].headers.Authorization).toBe("Bearer fresh-jwt");
  });

  it("emits auth:unauthorized and clears the token when refresh fails", async () => {
    let token: string | null = "expired-jwt";
    configureAuth({
      getAccessToken: () => token,
      setAccessToken: (t) => {
        token = t;
      },
      clearAccessToken: () => {
        token = null;
      },
    });

    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
      .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401));
    vi.stubGlobal("fetch", fetchMock);

    const listener = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, listener);

    await expect(apiFetch("/products")).rejects.toBeInstanceOf(Error);
    expect(listener).toHaveBeenCalledTimes(1);
    expect(token).toBeNull();

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, listener);
  });

  // /auth/me is the bootstrap call of every page load: the access token
  // lives in memory only, so there is none at first. The SPA refreshes
  // BEFORE calling it, so a logged-in reload never produces a 401 (which
  // the browser console reports as an error even when nothing is wrong)
  // and the session comes back in two requests instead of three.
  it("refreshes before the first /auth/me of a page load", async () => {
    const fetchMock = vi
      .fn()
      // First call: the silent refresh, authenticated by the cookie.
      .mockResolvedValueOnce(
        jsonResponse({ access_token: "fresh-jwt", expires_in: 900 }),
      )
      // Second call: /auth/me already carrying the fresh bearer.
      .mockResolvedValueOnce(jsonResponse({ id: 7, email: "ada@example.com" }));
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/auth/me")).resolves.toEqual({
      id: 7,
      email: "ada@example.com",
    });

    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock.mock.calls[0][0]).toBe("/api/auth/refresh");
    expect(fetchMock.mock.calls[1][1].headers.Authorization).toBe(
      "Bearer fresh-jwt",
    );
  });

  // Logged out: the refresh answers 401 first — the server has just
  // confirmed there is no session. /auth/me is NOT sent afterwards (its
  // 401 would only add a second console error to an answer we already
  // have), the "known logged out" flag is stored so the next page load
  // stays completely silent, and the guards are told the session is gone.
  it("answers null without a second request when the session is gone", async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(
      jsonResponse({ error: "invalid or expired refresh token" }, 401),
    );
    vi.stubGlobal("fetch", fetchMock);

    const listener = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, listener);

    await expect(apiFetch("/auth/me")).resolves.toBeNull();
    // Only the refresh went out; /auth/me stayed home.
    expect(fetchMock).toHaveBeenCalledTimes(1);
    // The guard must learn that the session is gone, so it can redirect.
    expect(listener).toHaveBeenCalledTimes(1);
    // Remembered for the next page load.
    expect(isKnownLoggedOut()).toBe(true);

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, listener);
  });

  // Once the session is known dead, the bootstrap of /login and
  // /register must not touch the network at all: no refresh 401, no
  // /auth/me 401 in the browser console, and the form renders at once.
  it("sends nothing at all for /auth/me when the session is known dead", async () => {
    markNoSession();
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/auth/me")).resolves.toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  // Brand new browser: no verdict in localStorage AND no hint cookie
  // from the server → there is no session here. One request would be
  // enough to learn that, but it would log two 401 errors in the
  // console of a user who is simply visiting /login for the first time.
  it("asks nothing on a browser that never had a session", async () => {
    document.cookie = `${SESSION_HINT_COOKIE}=; path=/; max-age=0`;
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/auth/me")).resolves.toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(isKnownLoggedOut()).toBe(true);
  });

  // A returning user (hint cookie present, no verdict yet) must still
  // bootstrap normally: refresh → me, both 200, no guessing.
  it("bootstraps normally when the server sends a session hint", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        jsonResponse({ access_token: "fresh-jwt", expires_in: 900 }),
      )
      .mockResolvedValueOnce(jsonResponse({ id: 7, email: "ada@example.com" }));
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/auth/me")).resolves.toEqual({
      id: 7,
      email: "ada@example.com",
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock.mock.calls[0][0]).toBe("/api/auth/refresh");
  });

  // A successful refresh proves a session exists again (login, or the
  // cookie came back): the flag must be dropped or the SPA would keep
  // answering "logged out" forever.
  it("clears the known-logged-out flag when a refresh succeeds", async () => {
    markNoSession();
    const fetchMock = vi
      .fn()
      // The protected endpoint 401s (no bearer), then the refresh
      // succeeds with the cookie, then the retry goes through.
      .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
      .mockResolvedValueOnce(
        jsonResponse({ access_token: "fresh-jwt", expires_in: 900 }),
      )
      .mockResolvedValueOnce(jsonResponse([{ id: 1 }]));
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/products")).resolves.toEqual([{ id: 1 }]);
    expect(isKnownLoggedOut()).toBe(false);
  });

  // A 401 from /auth/login is a wrong password, not an expired token:
  // refreshing would clear a valid session and mask the form error.
  it("does not refresh when /auth/login answers 401", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(jsonResponse({ error: "invalid email or password" }, 401));
    vi.stubGlobal("fetch", fetchMock);

    const listener = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, listener);

    await expect(apiFetch("/auth/login")).rejects.toMatchObject({
      name: "ApiError",
      status: 401,
      message: "invalid email or password",
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(listener).not.toHaveBeenCalled();

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, listener);
  });

  // The reverse proxy can answer an API fetch with its HTML challenge
  // page (status 200, text/html). The refresh cookie is still valid, so
  // the session must NOT be declared dead: no auth:unauthorized, no
  // token wipe — otherwise a logged-in user is bounced to /login.
  it("keeps the session when the refresh answers HTML instead of JSON", async () => {
    let token: string | null = "expired-jwt";
    configureAuth({
      getAccessToken: () => token,
      setAccessToken: (t) => {
        token = t;
      },
      clearAccessToken: () => {
        token = null;
      },
    });

    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
      .mockResolvedValueOnce(
        new Response("<html>making sure you're not a bot</html>", {
          status: 200,
          headers: { "Content-Type": "text/html" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock);

    const listener = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, listener);

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      kind: "parse",
      status: 200,
    });
    // The in-memory token survives and the guard is never told to leave.
    expect(token).toBe("expired-jwt");
    expect(listener).not.toHaveBeenCalled();

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, listener);
  });

  // Some proxies answer a challenge with 401 + HTML. Only a JSON 401 is
  // the backend saying "the refresh cookie is no longer valid".
  it("treats a non-JSON 401 from refresh as unknown, not as a dead session", async () => {
    let token: string | null = "expired-jwt";
    configureAuth({
      getAccessToken: () => token,
      setAccessToken: (t) => {
        token = t;
      },
      clearAccessToken: () => {
        token = null;
      },
    });

    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
      .mockResolvedValueOnce(
        new Response("<html>challenge</html>", {
          status: 401,
          headers: { "Content-Type": "text/html" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock);

    const listener = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, listener);

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      kind: "parse",
      status: 401,
    });
    expect(token).toBe("expired-jwt");
    expect(listener).not.toHaveBeenCalled();

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, listener);
  });

  // A dropped connection during the refresh says nothing about the
  // session: keep the token, report the outage instead.
  it("keeps the session when the refresh cannot reach the server", async () => {
    let token: string | null = "expired-jwt";
    configureAuth({
      getAccessToken: () => token,
      setAccessToken: (t) => {
        token = t;
      },
      clearAccessToken: () => {
        token = null;
      },
    });

    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
      .mockRejectedValueOnce(new TypeError("Failed to fetch"));
    vi.stubGlobal("fetch", fetchMock);

    const unauthorized = vi.fn();
    const unreachable = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);
    window.addEventListener(API_UNREACHABLE_EVENT, unreachable);

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      kind: "network",
      status: 0,
    });
    expect(token).toBe("expired-jwt");
    expect(unauthorized).not.toHaveBeenCalled();
    expect(unreachable).toHaveBeenCalledTimes(1);

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);
    window.removeEventListener(API_UNREACHABLE_EVENT, unreachable);
  });

  // Cross-tab single flight: without the Web Lock, two tabs refreshing at
  // the same time present the same cookie, the loser gets a 401 and its
  // response deletes the cookie the winner just received.
  it("runs the silent refresh under the cross-tab Web Lock", async () => {
    const request = vi.fn((_name: string, cb: () => unknown) => cb());
    vi.stubGlobal("navigator", { locks: { request } });

    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
      .mockResolvedValueOnce(
        jsonResponse({ access_token: "fresh-jwt", expires_in: 900 }),
      )
      .mockResolvedValueOnce(jsonResponse([{ id: 1 }]));
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/products")).resolves.toEqual([{ id: 1 }]);
    expect(request).toHaveBeenCalledWith("auth-refresh", expect.any(Function));
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });

  // --- Offline reload bootstrap (phase 3) -----------------------------
  // The refresh POST cannot reach the server while offline, but the
  // session may well be alive: /auth/me goes out anyway and the Service
  // Worker answers it from the Cache API, so a logged-in user gets their
  // app back instead of a "couldn't verify your session" screen.

  it("keeps bootstrapping from the cache when the refresh cannot connect", async () => {
    const unauthorized = vi.fn();
    const unreachable = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);
    window.addEventListener(API_UNREACHABLE_EVENT, unreachable);

    const fetchMock = vi
      .fn()
      // The refresh never leaves the ground…
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      // …but /auth/me is answered from the SW cache.
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ id: 7, email: "ada@example.com" }), {
          status: 200,
          headers: {
            "Content-Type": "application/json",
            "X-API-Source": "cache",
          },
        }),
      );
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/auth/me")).resolves.toEqual({
      id: 7,
      email: "ada@example.com",
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock.mock.calls[0][0]).toBe("/api/auth/refresh");
    expect(fetchMock.mock.calls[1][0]).toBe("/api/auth/me");
    // The session was never declared dead.
    expect(unauthorized).not.toHaveBeenCalled();
    expect(isKnownLoggedOut()).toBe(false);
    // The outage itself is still reported for the banner.
    expect(unreachable).toHaveBeenCalledTimes(1);

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);
    window.removeEventListener(API_UNREACHABLE_EVENT, unreachable);
  });

  it("treats a 401 after a failed refresh as unverified, not as a dead session", async () => {
    const unauthorized = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);

    const fetchMock = vi
      .fn()
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockResolvedValueOnce(jsonResponse({ error: "unauthorized" }, 401));
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/auth/me")).rejects.toMatchObject({
      name: "ApiError",
      status: 401,
      unverified: true,
    });
    // No redirect signal, no "known logged out" verdict: the guard must
    // show its retry screen, and the retry decides for real.
    expect(unauthorized).not.toHaveBeenCalled();
    expect(isKnownLoggedOut()).toBe(false);

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);
  });

  it("surfaces a network failure when neither refresh nor /auth/me connects", async () => {
    const unauthorized = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);

    const fetchMock = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/auth/me")).rejects.toMatchObject({
      kind: "network",
      status: 0,
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(unauthorized).not.toHaveBeenCalled();
    expect(isKnownLoggedOut()).toBe(false);

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);
  });

  // A gateway failure (nginx answers 502 while the backend container is
  // down, vite's proxy answers 500 on ECONNREFUSED) is NOT an answer
  // from the backend: it says nothing about the session, so the
  // bootstrap keeps going to /auth/me exactly as when the refresh never
  // left the page. Without this, a reload with the backend stopped
  // landed on the retry screen instead of inside the app.
  it("keeps bootstrapping when the refresh answers a gateway failure", async () => {
    const unauthorized = vi.fn();
    const unreachable = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);
    window.addEventListener(API_UNREACHABLE_EVENT, unreachable);

    const fetchMock = vi
      .fn()
      // The proxy answers for the backend it cannot reach…
      .mockResolvedValueOnce(
        new Response("<html>502 Bad Gateway</html>", {
          status: 502,
          headers: { "Content-Type": "text/html" },
        }),
      )
      // …and /auth/me is answered from the SW cache.
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ id: 7, email: "ada@example.com" }), {
          status: 200,
          headers: {
            "Content-Type": "application/json",
            "X-API-Source": "cache",
          },
        }),
      );
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/auth/me")).resolves.toEqual({
      id: 7,
      email: "ada@example.com",
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock.mock.calls[0][0]).toBe("/api/auth/refresh");
    expect(fetchMock.mock.calls[1][0]).toBe("/api/auth/me");
    // The session was never declared dead…
    expect(unauthorized).not.toHaveBeenCalled();
    expect(isKnownLoggedOut()).toBe(false);
    // …while the outage itself is still reported for the banner.
    expect(unreachable).toHaveBeenCalledTimes(1);

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, unauthorized);
    window.removeEventListener(API_UNREACHABLE_EVENT, unreachable);
  });

  it("does not claim the API is reachable for an answer served from the cache", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify([]), {
          status: 200,
          headers: {
            "Content-Type": "application/json",
            "X-API-Source": "cache",
          },
        }),
      ),
    );

    const reachable = vi.fn();
    window.addEventListener(API_REACHABLE_EVENT, reachable);

    await apiFetch("/products");

    // The Cache API answered, not the network: the /api/health
    // heartbeat owns the verdict about connectivity.
    expect(reachable).not.toHaveBeenCalled();

    window.removeEventListener(API_REACHABLE_EVENT, reachable);
  });
});

describe("apiFetch response source", () => {
  it("reports the network as the source by default", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse([{ id: 1 }])),
    );

    const listener = vi.fn();
    window.addEventListener(API_RESPONSE_EVENT, listener);

    await apiFetch("/products");

    const detail = (
      listener.mock.calls[0][0] as CustomEvent<ApiResponseDetail>
    ).detail;
    expect(detail).toMatchObject({
      path: "/products",
      method: "GET",
      status: 200,
      source: "network",
    });

    window.removeEventListener(API_RESPONSE_EVENT, listener);
  });

  it("reports cache when the Service Worker marks the answer", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify([]), {
          status: 200,
          headers: {
            "Content-Type": "application/json",
            "X-API-Source": "cache",
          },
        }),
      ),
    );

    const listener = vi.fn();
    window.addEventListener(API_RESPONSE_EVENT, listener);

    await apiFetch("/products");

    const detail = (
      listener.mock.calls[0][0] as CustomEvent<ApiResponseDetail>
    ).detail;
    expect(detail.source).toBe("cache");

    window.removeEventListener(API_RESPONSE_EVENT, listener);
  });
});

describe("apiMutation", () => {
  it("invalidates the declared keys after a successful mutation", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(jsonResponse({ id: 1 }, 201));
    vi.stubGlobal("fetch", fetchMock);
    const invalidate = vi.fn();
    configureInvalidation(invalidate);

    await expect(
      apiMutation("/sales", {
        method: "POST",
        body: { total: 10 },
        invalidates: [["products"], ["sales"]],
      }),
    ).resolves.toEqual({ id: 1 });

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/sales",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ total: 10 }),
      }),
    );
    expect(invalidate).toHaveBeenCalledWith([["products"], ["sales"]]);
  });

  it("invalidates nothing when the mutation fails", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "conflict" }, 409)),
    );
    const invalidate = vi.fn();
    configureInvalidation(invalidate);

    await expect(
      apiMutation("/sales", {
        method: "POST",
        body: { total: 10 },
        invalidates: [["products"]],
      }),
    ).rejects.toMatchObject({ status: 409, message: "conflict" });

    expect(invalidate).not.toHaveBeenCalled();
  });

  it("sends DELETE without a body or Content-Type", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);
    configureInvalidation(vi.fn());

    await expect(
      apiMutation<void>("/products/1", {
        method: "DELETE",
        invalidates: [["products"]],
      }),
    ).resolves.toBeUndefined();

    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect(init.method).toBe("DELETE");
    expect(init.body).toBeUndefined();
    expect((init.headers as Record<string, string>)["Content-Type"]).toBeUndefined();
  });

  // navigator.onLine only negates: when the browser says there is no
  // network the request is doomed, so the choke point fails it in 0 ms
  // without touching fetch (and without invalidating anything).
  it("fails immediately when the browser reports offline", async () => {
    vi.stubGlobal("navigator", { onLine: false });
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    const invalidate = vi.fn();
    configureInvalidation(invalidate);

    await expect(
      apiMutation("/sales", {
        method: "POST",
        body: { total: 10 },
        invalidates: [["sales"]],
      }),
    ).rejects.toMatchObject({ kind: "offline", status: 0 });

    expect(fetchMock).not.toHaveBeenCalled();
    expect(invalidate).not.toHaveBeenCalled();
  });
});
