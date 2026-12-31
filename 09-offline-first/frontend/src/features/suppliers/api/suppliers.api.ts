import { apiFetch, apiMutation } from "@/lib/api";
import { SUPPLIERS_KEY } from "../hooks/keys";
import type {
  Supplier,
  SupplierDetail,
  SupplierImportItem,
  SupplierImportResult,
  SupplierInput,
} from "../types/suppliers.types";

const RESOURCE = "/admin/suppliers";

// GET /api/admin/suppliers → 200 with the suppliers list
export const listSuppliers = () => apiFetch<Supplier[]>(RESOURCE);

// GET /api/admin/suppliers/{id} → 200 with the supplier + item count
export const getSupplier = (id: number) =>
  apiFetch<SupplierDetail>(`${RESOURCE}/${id}`);

// POST /api/admin/suppliers: one supplier → 201, or a batch ({ values }) →
// 200 with the counts. It is one insert operation: a single object is the
// create body and an array travels wrapped in `values`; the backend writes
// suppliers and their offers in a single transaction.
export function createSupplier(data: SupplierInput): Promise<Supplier>;
export function createSupplier(
  values: SupplierImportItem[],
): Promise<SupplierImportResult>;
export function createSupplier(
  data: SupplierInput | SupplierImportItem[],
): Promise<Supplier | SupplierImportResult> {
  // A batch is the inventory import: its new offers reprice ingredients
  // and products. A single supplier is inserted optimistically by the hook.
  return apiMutation<Supplier | SupplierImportResult>(RESOURCE, {
    method: "POST",
    body: Array.isArray(data) ? { values: data } : data,
    ...(Array.isArray(data)
      ? {
          invalidates: [
            SUPPLIERS_KEY,
            ["inventory"],
            ["ingredients"],
            ["products"],
          ],
        }
      : {}),
  });
}

// PATCH /api/admin/suppliers/{id} → 200 with the row after a full edit
export const updateSupplier = (id: number, data: SupplierInput) =>
  apiMutation<Supplier>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: data,
    invalidates: [SUPPLIERS_KEY, ["inventory"]],
  });

// DELETE /api/admin/suppliers/{id} → 204 (linked inventory keeps its
// rows, the supplier_id becomes NULL)
export const deleteSupplier = (id: number) =>
  apiMutation<void>(`${RESOURCE}/${id}`, {
    method: "DELETE",
    invalidates: [SUPPLIERS_KEY, ["inventory"]],
  });
