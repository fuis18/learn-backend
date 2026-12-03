import { afterEach, describe, expect, it, vi } from "vitest";

import {
  AUTH_UNAUTHORIZED_EVENT,
  ApiError,
  apiFetch,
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

  it("posts the login payload and returns the user", async () => {
    const user = {
      id: 1,
      username: "Ada",
      email: "ada@example.com",
      created_at: "2026-01-01T00:00:00Z",
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(user));
    vi.stubGlobal("fetch", fetchMock);

    await expect(
      loginUser({ email: "ada@example.com", password: "password123" }),
    ).resolves.toEqual(user);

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
        jsonResponse({ id: 1, username: "Ada", email: "ada@example.com" }, 201),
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

  it("emits auth:unauthorized when a protected endpoint answers 401", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "expired" }, 401)),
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
