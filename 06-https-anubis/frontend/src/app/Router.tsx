import { BrowserRouter, Routes, Route } from "react-router";
import App from "./App.tsx";

import Registry from "@/pages/Registry.tsx";
import Products from "@/pages/Products.tsx";
import Sales from "@/pages/Sales.tsx";

function Router() {
  return (
    <BrowserRouter>
      <Routes>
        <Route element={<App />}>
          <Route path="/" element={<Registry />} />
          <Route path="/products" element={<Products />} />
          <Route path="/sales" element={<Sales />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}

export default Router;
