import Header, { type NavItem } from "@/components/Header";
import "./App.css";
import { Outlet } from "react-router";
import { Suspense } from "react";

/** Navigation options for the main app shell. */
const NAV_ITEMS: NavItem[] = [
  { label: "Registry", to: "/" },
  { label: "Products", to: "/products" },
  { label: "Recipes", to: "/recipes" },
  { label: "Inventory", to: "/inventory" },
  { label: "Ingredients", to: "/ingredients" },
  { label: "Sales", to: "/sales" },
];

function App() {
  return (
    <>
      <Header navItems={NAV_ITEMS} />
      <Suspense fallback={<div className="p-6">Loading Page...</div>}>
        <Outlet />
      </Suspense>
    </>
  );
}

export default App;
