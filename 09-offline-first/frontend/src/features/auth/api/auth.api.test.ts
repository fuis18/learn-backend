import { afterEach, describe, expect, it, vi } from "vitest";

import {
  AUTH_UNAUTHORIZED_EVENT,
  ApiError,
  apiFetch,
  configureAuth,
} from "@/lib/api";
import { loginUser, registerUser } from "./auth.api";

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("auth.api", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("posts the login payload and returns the auth response", async () => {
    const resp = {
      user: {
        id: 1,
        username: "Ada",
        email: "ada@example.com",
        created_at: "2026-01-01T00:00:00Z",
      },
      access_token: "jwt-xyz",
      expires_in: 900,
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(resp));
    vi.stubGlobal("fetch", fetchMock);

    await expect(
      loginUser({ email: "ada@example.com", password: "password123" }),
    ).resolves.toEqual(resp);

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/auth/login",
      expect.objectContaining({
        method: "POST",
        credentials: "same-origin",
        body: JSON.stringify({
          email: "ada@example.com",
          password: "password123",
        }),
      }),
    );
  });

  it("sends the registration payload", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(
        jsonResponse(
          {
            user: { id: 1, username: "Ada", email: "ada@example.com" },
            access_token: "jwt",
            expires_in: 900,
          },
          201,
        ),
      );
    vi.stubGlobal("fetch", fetchMock);

    await registerUser({
      username: "Ada",
      email: "ada@example.com",
      password: "password123",
    });

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/auth/register",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("throws ApiError with the server message on 401", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValue(
          jsonResponse({ error: "invalid email or password" }, 401),
        ),
    );

    await expect(
      loginUser({ email: "ada@example.com", password: "wrong" }),
    ).rejects.toMatchObject({
      name: "ApiError",
      status: 401,
      message: "invalid email or password",
    });
  });

  it("emits auth:unauthorized when a protected endpoint answers 401 and refresh fails", async () => {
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

    // Two fetch calls: the protected endpoint 401s, then the refresh also
    // 401s (no refresh cookie / expired). The original 401 path is not in
    // the NO_SILENT_REFRESH list (/products, and also /auth/me) so it
    // triggers the refresh path and the auth:unauthorized event.
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
        .mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401)),
    );

    const listener = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, listener);

    await expect(apiFetch("/products")).rejects.toBeInstanceOf(ApiError);
    expect(listener).toHaveBeenCalledTimes(1);

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, listener);
  });

  it("does not emit auth:unauthorized for auth endpoints", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "bad login" }, 401)),
    );

    const listener = vi.fn();
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, listener);

    await expect(
      loginUser({ email: "ada@example.com", password: "wrong" }),
    ).rejects.toBeInstanceOf(ApiError);
    expect(listener).not.toHaveBeenCalled();

    window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, listener);
  });
});
