import { apiFetch, apiMutation } from "@/lib/api";
import type { CreateInventory, Inventory } from "../types/inventory.types";

const RESOURCE = "/inventory";

// A presentation write can change the cheapest price per base unit, which
// reprices ingredients, recipes and products.
const PRESENTATION_IMPACT = [
  ["inventory"],
  ["ingredients"],
  ["recipes"],
  ["products"],
] as const;

// GET /api/inventory
export const listInventory = () => apiFetch<Inventory[]>(RESOURCE);

// GET /api/inventory?like=soda → inventory whose name contains "soda" (server caps at 20)
export const getInventoryByLike = (name: string) =>
  apiFetch<Inventory[]>(`${RESOURCE}?like=${encodeURIComponent(name)}`);

// GET /api/inventory?ingredientId=7 → the presentations of one ingredient
export const listInventoryByIngredient = (ingredientId: number) =>
  apiFetch<Inventory[]>(`${RESOURCE}?ingredientId=${ingredientId}`);

// GET /api/inventory/{id}
export const getInventory = (id: number) =>
  apiFetch<Inventory>(`${RESOURCE}/${id}`);

// POST /api/inventory → 201
export const createInventory = (data: CreateInventory) =>
  apiMutation<Inventory>(RESOURCE, {
    method: "POST",
    body: data,
    invalidates: PRESENTATION_IMPACT,
  });

// PATCH /api/inventory/{id} → updates only the fields sent
export const updateInventory = (id: number, data: Partial<CreateInventory>) =>
  apiMutation<Inventory>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: data,
    invalidates: PRESENTATION_IMPACT,
  });

// DELETE /api/inventory/{id} → 204
export const deleteInventory = (id: number) =>
  apiMutation<void>(`${RESOURCE}/${id}`, {
    method: "DELETE",
    invalidates: PRESENTATION_IMPACT,
  });
