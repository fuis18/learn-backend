import { apiFetch } from "@/lib/api";
import type {
  CreateInventory,
  Inventory,
  Quote,
  StockInput,
} from "../types/inventory.types";

const RESOURCE = "/inventory";

// GET /api/inventory
export const listInventory = () => apiFetch<Inventory[]>(RESOURCE);

// GET /api/inventory?like=flour → stock rows whose name contains "flour" (server caps at 20)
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

// POST /api/inventory/{id}/stock → 200 with the row after the addition.
// The quantity is measured in unitId (the ingredient's own unit when 0/absent)
// and converted to it before being summed.
export const addInventoryStock = (id: number, data: StockInput) =>
  apiFetch<Inventory>(`${RESOURCE}/${id}/stock`, {
    method: "POST",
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
