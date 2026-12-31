import { Route, Routes } from "react-router";
import { act, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api";
import { createTestQueryClient, renderWithProviders } from "@/test/utils";
import * as authApi from "../api/auth.api";
import { AUTH_ME_KEY } from "../hooks/useAuth";
import PublicOnly from "./PublicOnly";
import RequireAuth from "./RequireAuth";

vi.mock("../api/auth.api", () => ({
  getCurrentUser: vi.fn(),
  loginUser: vi.fn(),
  logoutUser: vi.fn(),
  registerUser: vi.fn(),
}));

const mocked = vi.mocked(authApi);

const user = {
  id: 1,
  username: "Ada",
  email: "ada@example.com",
  created_at: "2026-01-01T00:00:00Z",
};

const routes = (
  <Routes>
    <Route path="/login" element={<p>Login page</p>} />
    <Route path="/" element={<p>Home page</p>} />
    <Route element={<RequireAuth />}>
      <Route path="/secret" element={<p>Secret page</p>} />
    </Route>
    <Route element={<PublicOnly />}>
      <Route path="/register" element={<p>Register page</p>} />
    </Route>
  </Routes>
);

describe("RequireAuth", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("redirects to /login when there is no session", async () => {
    mocked.getCurrentUser.mockRejectedValue(new ApiError("no session", 401));
    renderWithProviders(routes, { route: "/secret" });

    expect(await screen.findByText("Login page")).toBeInTheDocument();
    expect(screen.queryByText("Secret page")).not.toBeInTheDocument();
  });

  it("renders the protected route with a session", async () => {
    mocked.getCurrentUser.mockResolvedValue(user);
    renderWithProviders(routes, { route: "/secret" });

    expect(await screen.findByText("Secret page")).toBeInTheDocument();
  });

  it("shows a retry screen when the server cannot be reached", async () => {
    mocked.getCurrentUser.mockRejectedValue(new ApiError("server", 500));
    renderWithProviders(routes, { route: "/secret" });

    expect(
      await screen.findByText("We couldn't verify your session"),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Retry" }),
    ).toBeInTheDocument();
  });

  // The banner invalidates every query when the server comes back; if the
  // API then answers with an error, the cached session must keep the app
  // usable — the API still has the last word (a dead session answers 401 on
  // the next call and redirects then).
  it("keeps the protected route when a refetch fails but the session is cached", async () => {
    const queryClient = createTestQueryClient();
    mocked.getCurrentUser.mockResolvedValue(user);
    const { queryClient: client } = renderWithProviders(routes, {
      route: "/secret",
      queryClient,
    });
    expect(await screen.findByText("Secret page")).toBeInTheDocument();

    mocked.getCurrentUser.mockRejectedValue(new ApiError("server", 500));
    await act(async () => {
      await client.invalidateQueries();
    });
    // The guard only re-renders when the observer notifies (a scheduled
    // batch): wait for the failed refetch to land so the assertions below
    // cannot pass just because React has not flushed the update yet.
    await waitFor(
      () => expect(client.getQueryState(AUTH_ME_KEY)?.status).toBe("error"),
      { timeout: 5000 },
    );

    expect(screen.getByText("Secret page")).toBeInTheDocument();
    expect(
      screen.queryByText("We couldn't verify your session"),
    ).not.toBeInTheDocument();
  });
});

describe("PublicOnly", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("renders the login form when logged out", async () => {
    mocked.getCurrentUser.mockRejectedValue(new ApiError("no session", 401));
    renderWithProviders(routes, { route: "/register" });

    expect(await screen.findByText("Register page")).toBeInTheDocument();
  });

  it("sends an authenticated user back home", async () => {
    mocked.getCurrentUser.mockResolvedValue(user);
    renderWithProviders(routes, { route: "/register" });

    expect(await screen.findByText("Home page")).toBeInTheDocument();
    expect(screen.queryByText("Register page")).not.toBeInTheDocument();
  });

  // With a cached session this guard redirects home before the refetch can
  // fail (and unmounts), so the error screen is only reachable when there
  // is nothing cached — the rule must still hold there: an error with no
  // data is exactly what deserves the full-screen retry.
  it("shows a retry screen when the server cannot be reached", async () => {
    mocked.getCurrentUser.mockRejectedValue(new ApiError("server", 500));
    renderWithProviders(routes, { route: "/register" });

    expect(
      await screen.findByText("We couldn't reach the server"),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Retry" }),
    ).toBeInTheDocument();
  });
});
