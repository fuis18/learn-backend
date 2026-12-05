import { apiFetch } from "@/lib/api";
import type { LoginInput, RegisterInput, User } from "../types/auth.types";

const RESOURCE = "/auth";

// POST /api/auth/register → 201 + session cookie
export const registerUser = (data: RegisterInput) =>
  apiFetch<User>(`${RESOURCE}/register`, {
    method: "POST",
    body: JSON.stringify(data),
  });

// POST /api/auth/login → 200 + session cookie
export const loginUser = (data: LoginInput) =>
  apiFetch<User>(`${RESOURCE}/login`, {
    method: "POST",
    body: JSON.stringify(data),
  });

// POST /api/auth/logout → 204
export const logoutUser = () =>
  apiFetch<void>(`${RESOURCE}/logout`, { method: "POST" });

// GET /api/auth/me → 200 with the session user, 401 without a session
export const getCurrentUser = () => apiFetch<User>(`${RESOURCE}/me`);
