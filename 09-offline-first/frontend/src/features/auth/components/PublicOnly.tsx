import { Navigate, Outlet } from "react-router";

import ErrorState from "@/components/ErrorState";
import { getErrorMessage } from "@/lib/errors";
import { useMe } from "../hooks/useAuth";

/** Keeps an authenticated user out of /login and /register. */
const PublicOnly = () => {
  const { data, isLoading, isError, error, refetch, isFetching } = useMe();

  if (isLoading) {
    return (
      <div className="flex min-h-svh items-center justify-center p-6">
        <p className="text-muted-foreground">Checking your session...</p>
      </div>
    );
  }

  // Same rule as RequireAuth: with a cached session there is nothing to
  // block — a real expiry answers 401 on the next call and redirects then.
  if (isError && data === undefined) {
    return (
      <ErrorState
        title="We couldn't reach the server"
        description={getErrorMessage(
          error,
          "We could not reach the server. Please try again.",
        )}
        onRetry={() => void refetch()}
        retrying={isFetching}
      />
    );
  }

  if (data) {
    return <Navigate to="/" replace />;
  }

  return <Outlet />;
};

export default PublicOnly;
