import { apiFetch, apiMutation } from "@/lib/api";

import type {
  CreateSale,
  Sale,
  SaleItem,
  SaleReport,
} from "../types/sales.types";

const RESOURCE = "/sales";

export interface SalesDateFilter {
  from?: string;
  to?: string;
  timeFrom?: string;
  timeTo?: string;
}

// Response of GET /api/sales: one round trip returns the page plus the
// aggregates (count, total excluding reported sales, reported sale ids).
export interface SalesListResponse {
  items: Sale[];
  count: number;
  total: number;
  reportedIds: number[];
}

// Response of GET /api/sales/export: every sale and item matching the filter.
export interface SalesExportResponse {
  sales: Sale[];
  items: SaleItem[];
}

// Client-side format guards (UX + type safety). The backend re-validates and
// owns the semantics (range ordering, bounds, timezone conversion).
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;
const TIME_RE = /^([01]\d|2[0-3]):[0-5]\d$/;

const isDate = (v: string) => DATE_RE.test(v);
const isTime = (v: string) => TIME_RE.test(v);

// Validates and appends ?from=&to=&timeFrom=&timeTo= to params, checking
// formats before anything is sent. Pairs must be complete; incomplete pairs
// are dropped (same behaviour the UI had client-side).
const appendDateParams = (
  params: URLSearchParams,
  date?: SalesDateFilter,
): void => {
  if (!date) return;

  if (date.from && date.to && isDate(date.from) && isDate(date.to)) {
    params.set("from", date.from);
    params.set("to", date.to);
  }
  if (
    date.timeFrom &&
    date.timeTo &&
    isTime(date.timeFrom) &&
    isTime(date.timeTo)
  ) {
    params.set("timeFrom", date.timeFrom);
    params.set("timeTo", date.timeTo);
  }
};

// GET /api/sales → page + count + total + reportedIds in a single request
export const listSales = (
  limit: number,
  offset: number,
  date?: SalesDateFilter,
) => {
  const params = new URLSearchParams({
    limit: String(limit),
    offset: String(offset),
  });
  appendDateParams(params, date);
  return apiFetch<SalesListResponse>(`${RESOURCE}?${params.toString()}`);
};

// GET /api/sales/{id}/items → sale lines joined with products (name/code)
export const getSaleItems = (saleId: number) =>
  apiFetch<SaleItem[]>(`${RESOURCE}/${saleId}/items`);

// POST /api/sales → 201 (backend recomputes the total from the items)
// The sale spends product stock, so the cached products must refetch.
export const createSale = (data: CreateSale) =>
  apiMutation<Sale>(RESOURCE, {
    method: "POST",
    body: data,
    invalidates: [["products"]],
  });

// GET /api/sales/export → sales + items for the current filter (one request)
export const exportSales = (date?: SalesDateFilter) => {
  const params = new URLSearchParams();
  appendDateParams(params, date);
  const qs = params.toString();
  return apiFetch<SalesExportResponse>(`${RESOURCE}/export${qs ? `?${qs}` : ""}`);
};

// POST /api/sales/{id}/report → 201 (reason required, 409 if already reported)
export const createSaleReport = (saleId: number, reason: string) =>
  apiMutation<SaleReport>(`${RESOURCE}/${saleId}/report`, {
    method: "POST",
    body: { reason },
    invalidates: [["sales"]],
  });

// GET /api/sales/{id}/report → 404 when the sale has no report; the service
// maps that to null (SaleDialog renders no report).
export const getSaleReport = (saleId: number) =>
  apiFetch<SaleReport>(`${RESOURCE}/${saleId}/report`);

// DELETE /api/sales/{id}/report → 204
export const cancelSaleReport = (saleId: number) =>
  apiMutation<void>(`${RESOURCE}/${saleId}/report`, {
    method: "DELETE",
    invalidates: [["sales"]],
  });

// DELETE /api/sales/{id} → 204 (items and report cascade)
export const deleteSale = (saleId: number) =>
  apiMutation<void>(`${RESOURCE}/${saleId}`, {
    method: "DELETE",
    invalidates: [["sales"]],
  });
