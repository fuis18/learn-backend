import { Suspense } from "react";
import { Outlet } from "react-router";
import Header from "@/components/Header";
import { adminNavItems } from "@/features/admin";
import "./App.css";

/**
 * AdminApp is the shell served on the admin subdomain. It mirrors App.tsx
 * (Suspense + Outlet) but renders the shared Header with the admin's own
 * nav options (adminNavItems from the admin feature) instead of the main
 * app's (Products, Recipes, Sales, ...). The Header itself is shared: it
 * only renders whatever navItems it is given, so neither shell pulls the
 * other's links into its markup.
 */
const AdminApp = () => {
  return (
    <>
      <Header navItems={adminNavItems} />
      <Suspense fallback={<div className="p-6">Loading Page...</div>}>
        <Outlet />
      </Suspense>
    </>
  );
};

export default AdminApp;
