import { lazy } from "react";
import { BrowserRouter, Navigate, Routes, Route } from "react-router";
import App from "./App.tsx";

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

function Router() {
  return (
    <BrowserRouter>
      <Routes>
        <Route element={<PublicOnly />}>
          <Route path="/login" element={<SignInPage />} />
          <Route path="/register" element={<SignUpPage />} />
        </Route>

        <Route element={<RequireAuth />}>
          <Route element={<App />}>
            <Route path="/" element={<RegistryPage />} />
            <Route path="/ingredients" element={<IngredientsPage />} />
            <Route path="/products" element={<ProductsPage />} />
            <Route path="/recipes" element={<RecipesPage />} />
            <Route path="/sales" element={<SalesPage />} />
          </Route>
        </Route>

        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}

export default Router;
