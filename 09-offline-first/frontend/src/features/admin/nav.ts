import type { NavItem } from "@/components/Header";

/**
 * Navigation options for the admin subdomain shell. AdminApp passes this
 * array to the shared Header, so the admin's surface lives here as a
 * feature config instead of being hardcoded in the shell.
 */
export const adminNavItems: NavItem[] = [
  { label: "Suppliers", to: "/suppliers" },
  { label: "Sale reports", to: "/sale-reports" },
  { label: "Data", to: "/data" },
];
