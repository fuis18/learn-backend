import { apiFetch } from "@/lib/api";
import type {
  Supplier,
  SupplierDetail,
  SupplierInput,
} from "../types/suppliers.types";

const RESOURCE = "/admin/suppliers";

// GET /api/admin/suppliers → 200 with the suppliers list
export const listSuppliers = () => apiFetch<Supplier[]>(RESOURCE);

// GET /api/admin/suppliers/{id} → 200 with the supplier + item count
export const getSupplier = (id: number) =>
  apiFetch<SupplierDetail>(`${RESOURCE}/${id}`);

// POST /api/admin/suppliers → 201 with the created supplier
export const createSupplier = (data: SupplierInput) =>
  apiFetch<Supplier>(RESOURCE, {
    method: "POST",
    body: JSON.stringify(data),
  });

// PATCH /api/admin/suppliers/{id} → 200 with the row after a full edit
export const updateSupplier = (id: number, data: SupplierInput) =>
  apiFetch<Supplier>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  });

// DELETE /api/admin/suppliers/{id} → 204 (linked inventory keeps its
// rows, the supplier_id becomes NULL)
export const deleteSupplier = (id: number) =>
  apiFetch<void>(`${RESOURCE}/${id}`, { method: "DELETE" });
