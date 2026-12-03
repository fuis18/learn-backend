import { Route, Routes } from "react-router";
import { screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api";
import { renderWithProviders } from "@/test/utils";
import * as authApi from "../api/auth.api";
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
});
