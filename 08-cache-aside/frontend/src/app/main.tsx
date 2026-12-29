import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import ConnectionBanner from "@/components/ConnectionBanner";
import ErrorBoundary from "@/components/ErrorBoundary";
import { ApiError, configureInvalidation } from "@/lib/api";
import Router from "./Router";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (failureCount, error) => {
        // 4xx is a definitive answer and network/5xx failures are recovered
        // by the connectivity monitor: retrying only delays the feedback.
        if (error instanceof ApiError) {
          return false;
        }
        return failureCount < 1;
      },
      refetchOnWindowFocus: false,
    },
  },
});

// The data layer decides WHAT to invalidate after a mutation; this wires
// HOW it reaches the query cache.
configureInvalidation((keys) =>
  Promise.all(
    keys.map((queryKey) => queryClient.invalidateQueries({ queryKey })),
  ),
);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ErrorBoundary>
        <ConnectionBanner />
        <Router />
      </ErrorBoundary>
    </QueryClientProvider>
  </StrictMode>,
);
