import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { configureInvalidation } from "@/lib/api";
import Router from "./Router";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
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
      <Router></Router>
    </QueryClientProvider>
  </StrictMode>,
);
