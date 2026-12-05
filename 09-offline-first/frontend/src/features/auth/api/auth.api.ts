import { apiFetch } from "@/lib/api";
import type { LoginInput, RegisterInput, User } from "../types/auth.types";

const RESOURCE = "/auth";

/** Shape of the body returned by register, login and refresh. */
export interface AuthResponse {
  user: User;
  access_token: string;
  expires_in: number;
}

// POST /api/auth/register → 201 + refresh cookie + access token in body
export const registerUser = (data: RegisterInput) =>
  apiFetch<AuthResponse>(`${RESOURCE}/register`, {
    method: "POST",
    body: JSON.stringify(data),
  });

// POST /api/auth/login → 200 + refresh cookie + access token in body
export const loginUser = (data: LoginInput) =>
  apiFetch<AuthResponse>(`${RESOURCE}/login`, {
    method: "POST",
    body: JSON.stringify(data),
  });

// POST /api/auth/logout → 204 (the refresh cookie is cleared server-side)
export const logoutUser = () =>
  apiFetch<void>(`${RESOURCE}/logout`, { method: "POST" });

// GET /api/auth/me → 200 with the current user, null when there is no
// session (the bootstrap answers locally instead of firing a 401)
export const getCurrentUser = () => apiFetch<User | null>(`${RESOURCE}/me`);
