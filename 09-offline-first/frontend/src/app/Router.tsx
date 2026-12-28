import { lazy } from "react";
import { BrowserRouter, Navigate, Routes, Route } from "react-router";
import App from "./App.tsx";
import AdminApp from "./AdminApp.tsx";

import {
  PublicOnly,
  RequireAuth,
  SignInPage,
  SignUpPage,
} from "@/features/auth";

// Pages are loaded on demand so each route ships its own chunk and the
// initial bundle only contains the shell, auth and the first screen.
const RegistryPage = lazy(() => import("@/features/registry/components/RegistryPage"));
const ProductsPage = lazy(() => import("@/features/products/components/ProductsPage"));
const SalesPage = lazy(() =>
  import("@/features/sales/components/SalesPage").then((m) => ({
    default: m.SalesPage,
  })),
);
const IngredientsPage = lazy(() => import("@/features/ingredients/components/IngredientsPage"));
const RecipesPage = lazy(() => import("@/features/recipes/components/RecipesPage"));
const SaleReportsPage = lazy(() => import("@/features/sale-reports/components/SaleReportsPage"));
const SuppliersPage = lazy(() => import("@/features/suppliers/components/SuppliersPage"));
const DataPage = lazy(() => import("@/features/data/components/DataPage"));

/**
 * Detect the admin subdomain. The SPA bundle is the same for both
 * localhost and admin.localhost (a single nginx server_name with both
 * hosts), so the router branches on the hostname to choose the right set
 * of routes. Auth (login/signup) is reused: the same PublicOnly /
 * RequireAuth guards wrap both branches, and the same /login and
 * /register pages render on the admin subdomain too.
 *
 * The detection is intentionally permissive: any hostname starting with
 * "admin." is treated as the admin subdomain. This keeps the dev server
 * (admin.localhost:5173) and the production stack (admin.localhost over
 * TLS via nginx) on the same branch without extra config.
 */
function useIsAdminHost(): boolean {
  if (typeof window === "undefined") return false;
  return window.location.hostname.startsWith("admin.");
}

function Router() {
  const isAdmin = useIsAdminHost();

  return (
    <BrowserRouter>
      <Routes>
        {/* Auth routes are shared: the login and signup forms are reused
            on both subdomains, so an unauthenticated request to
            admin.localhost/something is redirected to /login on the same
            subdomain and then back to the admin pages. */}
        <Route element={<PublicOnly />}>
          <Route path="/login" element={<SignInPage />} />
          <Route path="/register" element={<SignUpPage />} />
        </Route>

        <Route element={<RequireAuth />}>
          {isAdmin ? (
            <Route element={<AdminApp />}>
              {/* Sale reports is the default admin screen (it was the
                  default tab before these became real routes). */}
              <Route path="/" element={<Navigate to="/suppliers" replace />} />
              <Route path="/sale-reports" element={<SaleReportsPage />} />
              <Route path="/suppliers" element={<SuppliersPage />} />
              <Route path="/data" element={<DataPage />} />
              {/* Fallback inside the admin shell: anything else stays on the
                  admin home rather than escaping to the main app. */}
              <Route
                path="*"
                element={<Navigate to="/sale-reports" replace />}
              />
            </Route>
          ) : (
            <Route element={<App />}>
              <Route path="/" element={<RegistryPage />} />
              <Route path="/ingredients" element={<IngredientsPage />} />
              <Route path="/products" element={<ProductsPage />} />
              <Route path="/recipes" element={<RecipesPage />} />
              <Route path="/sales" element={<SalesPage />} />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Route>
          )}
        </Route>
      </Routes>
    </BrowserRouter>
  );
}

export default Router;
