import {
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";

import { ApiError } from "@/lib/api";
import {
  getCurrentUser,
  loginUser,
  logoutUser,
  registerUser,
} from "../api/auth.api";
import { useTokenStore } from "../tokenStore";
import type { LoginInput, RegisterInput, User } from "../types/auth.types";

export const AUTH_ME_KEY = ["auth", "me"] as const;

/** Drops cached business data so a new session never sees the previous one. */
function clearBusinessQueries(queryClient: QueryClient) {
  queryClient.removeQueries({ queryKey: ["products"] });
  queryClient.removeQueries({ queryKey: ["sales"] });
}

/**
 * Current session.
 *
 * On a fresh page load there is no access token in memory; the first call
 * to /api/auth/me will 401 and apiFetch will silently try to refresh it
 * using the HttpOnly refresh cookie. If the refresh succeeds, the retry
 * of /api/auth/me goes through with the new bearer and returns the user.
 * If the refresh fails (no cookie, expired cookie), useMe returns null
 * and the auth guard sends the user to /login.
 *
 * A 401 here is therefore not an error: it simply means "not logged in".
 * Any other failure is propagated so the guard can show a retry screen.
 */
export function useMe() {
  return useQuery<User | null>({
    queryKey: AUTH_ME_KEY,
    queryFn: async () => {
      try {
        return await getCurrentUser();
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          return null;
        }
        throw err;
      }
    },
    retry: false,
    staleTime: 30_000,
  });
}

export function useLogin() {
  const queryClient = useQueryClient();
  const setToken = useTokenStore((s) => s.setToken);

  return useMutation({
    mutationFn: (input: LoginInput) => loginUser(input),
    onSuccess: (resp) => {
      setToken(resp.access_token, resp.expires_in);
      queryClient.setQueryData(AUTH_ME_KEY, resp.user);
      clearBusinessQueries(queryClient);
    },
  });
}

export function useRegister() {
  const queryClient = useQueryClient();
  const setToken = useTokenStore((s) => s.setToken);

  return useMutation({
    mutationFn: (input: RegisterInput) => registerUser(input),
    onSuccess: (resp) => {
      setToken(resp.access_token, resp.expires_in);
      queryClient.setQueryData(AUTH_ME_KEY, resp.user);
      clearBusinessQueries(queryClient);
    },
  });
}

export function useLogout() {
  const queryClient = useQueryClient();
  const clearToken = useTokenStore((s) => s.clear);

  return useMutation({
    mutationFn: logoutUser,
    // Even if the request fails, the local UI must stop showing the
    // account: the cookie is HttpOnly and can only be cleared by the
    // server, but the next reload will validate it again.
    onSettled: () => {
      clearToken();
      clearBusinessQueries(queryClient);
      queryClient.setQueryData(AUTH_ME_KEY, null);
    },
  });
}

/** Convenience view for components that only need the session state. */
export function useAuth() {
  const { data, isLoading, isError, error, refetch } = useMe();

  return {
    user: data ?? null,
    isAuthenticated: !!data,
    isLoading,
    isError,
    error,
    refetch,
  };
}
