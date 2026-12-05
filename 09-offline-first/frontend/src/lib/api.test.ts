import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  API_REACHABLE_EVENT,
  API_UNREACHABLE_EVENT,
  AUTH_UNAUTHORIZED_EVENT,
  apiFetch,
  configureAuth,
} from "./api";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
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
  // lives in memory only, so after a reload it is missing and the first
  // /auth/me answers 401. That 401 MUST trigger the silent refresh,
  // otherwise every reload sends the user back to /login even though the
  // HttpOnly refresh cookie is still valid.
  it("refreshes and retries /auth/me after a 401 (reload bootstrap)", async () => {
    const fetchMock = vi
      .fn()
      // First call: no access token in memory → 401.
      .mockResolvedValueOnce(jsonResponse({ error: "authentication required" }, 401))
      // Second call: the silent refresh, authenticated by the cookie.
      .mockResolvedValueOnce(
        jsonResponse({ access_token: "fresh-jwt", expires_in: 900 }),
      )
      // Third call: the retried /auth/me with the fresh bearer.
      .mockResolvedValueOnce(jsonResponse({ id: 7, email: "ada@example.com" }));
    vi.stubGlobal("fetch", fetchMock);

    await expect(apiFetch("/auth/me")).resolves.toEqual({
      id: 7,
      email: "ada@example.com",
    });

    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[1][0]).toBe("/api/auth/refresh");
    expect(fetchMock.mock.calls[2][1].headers.Authorization).toBe(
      "Bearer fresh-jwt",
    );
  });

  it("keeps the backend message when /auth/me cannot be refreshed", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: "authentication required" }, 401))
      // The refresh cookie is missing or expired → the session is gone.
      .mockResolvedValueOnce(jsonResponse({ error: "invalid or expired refresh token" }, 401));
    vi.stubGlobal("fetch", fetchMock);

    const listener = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, listener);

    await expect(apiFetch("/auth/me")).rejects.toMatchObject({
      name: "ApiError",
      status: 401,
      message: "authentication required",
    });
    // The guard must learn that the session is gone, so it can redirect.
    expect(listener).toHaveBeenCalledTimes(1);

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, listener);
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
});
