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

  if (isError) {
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
