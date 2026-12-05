import { apiFetch } from "@/lib/api";
import { reportedSalesSchema } from "../types/sale-reports.types";
import type { SaleReportItem } from "../types/sale-reports.types";

// GET /api/admin/sale-reports → 200 with the review queue: every
// reported sale (reason + status), newest report first. Parsed with zod
// so a shape drift surfaces as a query error instead of a broken page.
export const listReportedSales = () =>
  apiFetch<SaleReportItem[]>("/admin/sale-reports").then(
    reportedSalesSchema.parse,
  );

// POST /api/admin/sale-reports/{id}/approve → 204
// (409 when the report is already approved)
export const approveSaleReport = (saleId: number) =>
  apiFetch<void>(`/admin/sale-reports/${saleId}/approve`, { method: "POST" });

// DELETE /api/admin/sale-reports/{id} → 204 (404 when not reported)
export const cancelSaleReport = (saleId: number) =>
  apiFetch<void>(`/admin/sale-reports/${saleId}`, { method: "DELETE" });

// DELETE /api/sales/{id} → 204 (items and report cascade)
export const deleteSale = (saleId: number) =>
  apiFetch<void>(`/sales/${saleId}`, { method: "DELETE" });
