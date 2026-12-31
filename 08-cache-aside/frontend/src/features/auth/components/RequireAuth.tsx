import { useEffect } from "react";
import { Navigate, Outlet, useLocation } from "react-router";
import { useQueryClient } from "@tanstack/react-query";

import ErrorState from "@/components/ErrorState";
import { AUTH_UNAUTHORIZED_EVENT } from "@/lib/api";
import { getErrorMessage } from "@/lib/errors";
import { AUTH_ME_KEY, useMe } from "../hooks/useAuth";

/**
 * Blocks a protected route until the session is known. A 401 from any API
 * call (session expired) clears the cached user, which makes this guard
 * redirect without a reload.
 */
const RequireAuth = () => {
  const { data, isLoading, isError, error, refetch, isFetching } = useMe();
  const queryClient = useQueryClient();
  const location = useLocation();

  useEffect(() => {
    const handleUnauthorized = () => {
      queryClient.setQueryData(AUTH_ME_KEY, null);
    };
    window.addEventListener(AUTH_UNAUTHORIZED_EVENT, handleUnauthorized);
    return () =>
      window.removeEventListener(AUTH_UNAUTHORIZED_EVENT, handleUnauthorized);
  }, [queryClient]);

  if (isLoading) {
    return (
      <div className="flex min-h-svh items-center justify-center p-6">
        <p className="text-muted-foreground">Checking your session...</p>
      </div>
    );
  }

  // Only when the session is unknown: a failed refetch keeps the cached
  // user, and the API stays the authority (every call still answers 401
  // when the session is really gone, which clears the cache and redirects),
  // so a server hiccup must not lock a logged-in user out of the app.
  if (isError && data === undefined) {
    return (
      <ErrorState
        title="We couldn't verify your session"
        description={getErrorMessage(
          error,
          "We could not verify your session. Please try again.",
        )}
        onRetry={() => void refetch()}
        retrying={isFetching}
      />
    );
  }

  if (!data) {
    return (
      <Navigate
        to="/login"
        replace
        state={{ from: location.pathname + location.search }}
      />
    );
  }

  return <Outlet />;
};

export default RequireAuth;
