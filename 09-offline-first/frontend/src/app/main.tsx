import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import ConnectionBanner from "@/components/ConnectionBanner";
import StaleDataBanner from "@/components/StaleDataBanner";
import ErrorBoundary from "@/components/ErrorBoundary";
import {
  ApiError,
  configureAuth,
  configureInvalidation,
} from "@/lib/api";
import { useTokenStore, getAccessToken } from "@/features/auth";
import { registerServiceWorker } from "./registerSw";
import Router from "./Router";

// Wire the api layer to the in-memory access token store. The api module
// reads/writes the token via these callbacks instead of importing the
// store directly, so api.ts stays unit-testable in isolation.
configureAuth({
  getAccessToken,
  setAccessToken: (token, expiresInSec) =>
    useTokenStore.getState().setToken(token, expiresInSec),
  clearAccessToken: () => useTokenStore.getState().clear(),
});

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

// After the api layer is wired: the worker intercepts the requests those
// pieces issue (and serves them from the Cache API when offline).
registerServiceWorker();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ErrorBoundary>
        <ConnectionBanner />
        <StaleDataBanner />
        <Router />
      </ErrorBoundary>
    </QueryClientProvider>
  </StrictMode>,
);
