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
            <Route path="/products" element={<ProductsPage />} />
            <Route path="/sales" element={<SalesPage />} />
          </Route>
        </Route>

        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}

export default Router;
