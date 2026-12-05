import { BrowserRouter, Navigate, Routes, Route } from "react-router";
import App from "./App.tsx";

import {
  PublicOnly,
  RequireAuth,
  SignInPage,
  SignUpPage,
} from "@/features/auth";
import { ProductsPage } from "@/features/products";
import { RegistryPage } from "@/features/registry";
import { SalesPage } from "@/features/sales";
import { InventoryPage } from "@/features/inventory";
import { IngredientsPage } from "@/features/ingredients";
import { RecipesPage } from "@/features/recipes";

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
            <Route path="/inventory" element={<InventoryPage />} />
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
