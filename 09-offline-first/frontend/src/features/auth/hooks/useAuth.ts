import {
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";

import { ApiError } from "@/lib/api";
import { clearApiDataCache } from "@/lib/offlineCache";
import { markNoSession, markSessionAlive } from "@/lib/session";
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
  // The Service Worker's saved GET answers are keyed by URL only, not by
  // user: they belong to the session that fetched them and must go with
  // the query cache on every login, logout and register.
  void clearApiDataCache();
}

/**
 * Current session.
 *
 * On a fresh page load there is no access token in memory; apiFetch
 * refreshes BEFORE calling /api/auth/me using the HttpOnly refresh
 * cookie, so a logged-in reload is refresh 200 → me 200 with no 401 in
 * the console. If the session is already known to be dead (previous
 * logout or expired refresh), apiFetch answers null without any request
 * and the guard sends the user to /login — again with zero requests.
 *
 * A null result therefore means "not logged in", never an error.
 * Any other failure is propagated so the guard can show a retry screen.
 * Exception: a 401 flagged `unverified` (it arrived after a refresh
 * that never reached the server) is propagated too — the session state
 * is unknown, and answering null would bounce a possibly-logged-in user
 * to /login instead of offering the retry.
 */
export function useMe() {
  return useQuery<User | null>({
    queryKey: AUTH_ME_KEY,
    queryFn: async () => {
      try {
        return await getCurrentUser();
      } catch (err) {
        if (
          err instanceof ApiError &&
          err.status === 401 &&
          !err.unverified
        ) {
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
      markSessionAlive();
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
      markSessionAlive();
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
      // The cookie is gone (or about to be): the next page load must
      // not fire a doomed refresh + /auth/me pair just to find out.
      markNoSession();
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
