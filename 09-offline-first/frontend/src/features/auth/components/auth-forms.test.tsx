import { Route, Routes } from "react-router";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api";
import { renderWithProviders } from "@/test/utils";
import * as authApi from "../api/auth.api";
import { LoginForm } from "./login-form";
import { SignupForm } from "./signup-form";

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

// loginUser / registerUser now return { user, access_token, expires_in }
// instead of the bare user. Reuse a single fixture for both forms.
const authResponse = {
  user,
  access_token: "jwt-test",
  expires_in: 900,
};

describe("LoginForm", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("shows client-side validation before calling the API", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<LoginForm />, { route: "/login" });

    await browser.click(screen.getByRole("button", { name: "Login" }));

    expect(await screen.findByText("Invalid email")).toBeInTheDocument();
    expect(screen.getByText("Password is required")).toBeInTheDocument();
    expect(mocked.loginUser).not.toHaveBeenCalled();
  });

  it("shows the generic 401 returned by the API", async () => {
    mocked.loginUser.mockRejectedValue(
      new ApiError("invalid email or password", 401),
    );
    const browser = userEvent.setup();
    renderWithProviders(<LoginForm />, { route: "/login" });

    await browser.type(screen.getByLabelText("Email"), "ada@example.com");
    await browser.type(screen.getByLabelText("Password"), "password123");
    await browser.click(screen.getByRole("button", { name: "Login" }));

    expect(
      await screen.findByText("invalid email or password"),
    ).toBeInTheDocument();
  });

  it("submits valid credentials and returns to the requested route", async () => {
    mocked.loginUser.mockResolvedValue(authResponse);
    const browser = userEvent.setup();
    renderWithProviders(
      <Routes>
        <Route path="/login" element={<LoginForm />} />
        <Route path="/products" element={<p>Products page</p>} />
      </Routes>,
      { route: "/login", state: { from: "/products" } },
    );

    await browser.type(screen.getByLabelText("Email"), "ada@example.com");
    await browser.type(screen.getByLabelText("Password"), "password123");
    await browser.click(screen.getByRole("button", { name: "Login" }));

    await waitFor(() =>
      expect(mocked.loginUser).toHaveBeenCalledWith({
        email: "ada@example.com",
        password: "password123",
      }),
    );
    expect(await screen.findByText("Products page")).toBeInTheDocument();
  });
});

describe("SignupForm", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("rejects mismatched passwords", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<SignupForm />, { route: "/register" });

    await browser.type(screen.getByLabelText("Username"), "Ada Lovelace");
    await browser.type(screen.getByLabelText("Email"), "ada@example.com");
    await browser.type(screen.getByLabelText("Password"), "password123");
    await browser.type(
      screen.getByLabelText("Confirm Password"),
      "different",
    );
    await browser.click(screen.getByRole("button", { name: "Create account" }));

    expect(await screen.findByText("Passwords do not match")).toBeInTheDocument();
    expect(mocked.registerUser).not.toHaveBeenCalled();
  });

  it("registers and navigates to the app", async () => {
    mocked.registerUser.mockResolvedValue(authResponse);
    const browser = userEvent.setup();
    renderWithProviders(
      <Routes>
        <Route path="/register" element={<SignupForm />} />
        <Route path="/" element={<p>Home page</p>} />
      </Routes>,
      { route: "/register" },
    );

    await browser.type(screen.getByLabelText("Username"), "  Ada Lovelace  ");
    await browser.type(screen.getByLabelText("Email"), "ada@example.com");
    await browser.type(screen.getByLabelText("Password"), "password123");
    await browser.type(
      screen.getByLabelText("Confirm Password"),
      "password123",
    );
    await browser.click(screen.getByRole("button", { name: "Create account" }));

    await waitFor(() =>
      expect(mocked.registerUser).toHaveBeenCalledWith({
        username: "Ada Lovelace",
        email: "ada@example.com",
        password: "password123",
      }),
    );
    expect(await screen.findByText("Home page")).toBeInTheDocument();
  });

  it("maps a duplicate email 409 to the email field", async () => {
    mocked.registerUser.mockRejectedValue(
      new ApiError("email already registered", 409),
    );
    const browser = userEvent.setup();
    renderWithProviders(<SignupForm />, { route: "/register" });

    await browser.type(screen.getByLabelText("Username"), "Ada Lovelace");
    await browser.type(screen.getByLabelText("Email"), "ada@example.com");
    await browser.type(screen.getByLabelText("Password"), "password123");
    await browser.type(
      screen.getByLabelText("Confirm Password"),
      "password123",
    );
    await browser.click(screen.getByRole("button", { name: "Create account" }));

    expect(
      await screen.findByText("email already registered"),
    ).toBeInTheDocument();
  });
});
