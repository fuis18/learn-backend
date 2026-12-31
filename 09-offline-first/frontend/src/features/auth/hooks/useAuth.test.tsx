import type { ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError, configureAuth } from "@/lib/api";
import { isKnownLoggedOut, markNoSession } from "@/lib/session";
import * as authApi from "../api/auth.api";
import type { AuthResponse } from "../api/auth.api";
import { AUTH_ME_KEY, useLogin, useLogout, useMe } from "./useAuth";

vi.mock("../api/auth.api", () => ({
  getCurrentUser: vi.fn(),
  loginUser: vi.fn(),
  logoutUser: vi.fn(),
  registerUser: vi.fn(),
}));

const user = {
  id: 1,
  username: "Ada",
  email: "ada@example.com",
  created_at: "2026-01-01T00:00:00Z",
};

const authResp: AuthResponse = {
  user,
  access_token: "jwt-xyz",
  expires_in: 900,
};

const mocked = vi.mocked(authApi);

function setup() {
  // The token store is shared across tests via configureAuth. Reset it
  // to a fresh empty state so each test starts logged out.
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

  const queryClient = new QueryClient({
    defaultOptions: {
      // Keep cached data observable: gcTime 0 would collect the auth entry
      // immediately because no component observes it in a hook test.
      queries: { retry: false, gcTime: Infinity },
      mutations: { retry: false },
    },
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { queryClient, wrapper };
}

describe("useMe", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("turns a 401 from /me into a logged-out session", async () => {
    mocked.getCurrentUser.mockRejectedValue(new ApiError("no session", 401));
    const { wrapper } = setup();

    const { result } = renderHook(() => useMe(), { wrapper });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toBeNull();
  });

  it("returns the authenticated user when /me succeeds", async () => {
    mocked.getCurrentUser.mockResolvedValue(user);
    const { wrapper } = setup();

    const { result } = renderHook(() => useMe(), { wrapper });

    await waitFor(() => expect(result.current.data).toEqual(user));
  });

  it("does not swallow failures other than 401", async () => {
    mocked.getCurrentUser.mockRejectedValue(new ApiError("server", 500));
    const { wrapper } = setup();

    const { result } = renderHook(() => useMe(), { wrapper });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.data).toBeUndefined();
  });

  // After a bootstrap refresh that could not reach the server, a 401
  // means "could not verify", not "logged out": converting it into a
  // null session would bounce a possibly-logged-in user to /login. The
  // error must reach the guard, which shows its retry screen.
  it("keeps an unverified 401 as an error so the guard can retry", async () => {
    mocked.getCurrentUser.mockRejectedValue(
      new ApiError("unauthorized", 401, "http", true),
    );
    const { wrapper } = setup();

    const { result } = renderHook(() => useMe(), { wrapper });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.data).toBeUndefined();
    expect(isKnownLoggedOut()).toBe(false);
  });
});

describe("auth mutations", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("login stores the user and clears business queries", async () => {
    mocked.loginUser.mockResolvedValue(authResp);
    // Coming from a logged-out page load: the "known dead" flag is set.
    markNoSession();
    const { queryClient, wrapper } = setup();
    queryClient.setQueryData(["products"], [{ id: 99 }]);

    const { result } = renderHook(() => useLogin(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({
        email: "ada@example.com",
        password: "password123",
      });
    });

    expect(queryClient.getQueryData(AUTH_ME_KEY)).toEqual(user);
    expect(queryClient.getQueryData(["products"])).toBeUndefined();
    // A live session again: the next page load may ask the server.
    expect(isKnownLoggedOut()).toBe(false);
  });

  it("logout clears the cached user even when the request fails", async () => {
    mocked.logoutUser.mockRejectedValue(new Error("network"));
    const { queryClient, wrapper } = setup();
    queryClient.setQueryData(AUTH_ME_KEY, user);

    const { result } = renderHook(() => useLogout(), { wrapper });
    await act(async () => {
      await expect(result.current.mutateAsync()).rejects.toThrow("network");
    });

    expect(queryClient.getQueryData(AUTH_ME_KEY)).toBeNull();
    // Even on a failed logout the next bootstrap must stay silent: the
    // server validates the (possibly gone) cookie and answers anyway.
    expect(isKnownLoggedOut()).toBe(true);
  });
});
