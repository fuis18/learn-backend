import { apiFetch } from "@/lib/api";
import type { CreateInventory, Inventory, Quote } from "../types/inventory.types";

const RESOURCE = "/inventory";

// GET /api/inventory
export const listInventory = () => apiFetch<Inventory[]>(RESOURCE);

// GET /api/inventory?supplierId=7 → only the offers of that supplier (the
// accordion of the suppliers page fetches its own slice per expanded row).
export const listInventoryBySupplier = (supplierId: number) =>
  apiFetch<Inventory[]>(`${RESOURCE}?supplierId=${supplierId}`);

// GET /api/inventory?like=flour → offers whose ingredient name contains
// "flour" (server caps at 20)
export const getInventoryByLike = (name: string) =>
  apiFetch<Inventory[]>(`${RESOURCE}?like=${encodeURIComponent(name)}`);

// GET /api/inventory/{id}
export const getInventory = (id: number) =>
  apiFetch<Inventory>(`${RESOURCE}/${id}`);

// POST /api/inventory → 201
export const createInventory = (data: CreateInventory) =>
  apiFetch<Inventory>(RESOURCE, { method: "POST", body: JSON.stringify(data) });

// PATCH /api/inventory/{id} → updates only the fields sent
export const updateInventory = (id: number, data: Partial<CreateInventory>) =>
  apiFetch<Inventory>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  });

// GET /api/inventory/quote?ingredientId=&quantity=&unitId= → the supplier
// comparison for buying that much of that ingredient, ordered by score
// (total price balanced with the leftover), the winner flagged. unitId is
// optional — the quantity is read in the ingredient's own unit when absent.
export const quoteInventory = (
  ingredientId: number,
  quantity: number,
  unitId?: number,
) =>
  apiFetch<Quote>(
    `${RESOURCE}/quote?ingredientId=${ingredientId}&quantity=${quantity}${
      unitId ? `&unitId=${unitId}` : ""
    }`,
  );

// DELETE /api/inventory/{id} → 204
export const deleteInventory = (id: number) =>
  apiFetch<void>(`${RESOURCE}/${id}`, { method: "DELETE" });
