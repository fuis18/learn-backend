import { apiFetch, apiMutation } from "@/lib/api";
import { SUPPLIERS_KEY } from "@/features/suppliers/hooks/keys";
import type { CreateInventory, Inventory, Quote } from "../types/inventory.types";

const RESOURCE = "/inventory";

// An offer write can change the cheapest price per base unit, so it
// reprices ingredients, recipes and products. It also embeds the supplier
// name and the supplier detail carries the count of offers it sells.
const OFFER_IMPACT = [
  ["inventory"],
  ["ingredients"],
  ["recipes"],
  ["products"],
  SUPPLIERS_KEY,
] as const;

// GET /api/inventory
export const listInventory = () => apiFetch<Inventory[]>(RESOURCE);

// GET /api/inventory?supplierId=7 → only the offers of that supplier (the
// accordion of the suppliers page fetches its own slice per expanded row).
export const listInventoryBySupplier = (supplierId: number) =>
  apiFetch<Inventory[]>(`${RESOURCE}?supplierId=${supplierId}`);

// GET /api/inventory?ingredientId=7 → only the offers of that ingredient
// (the accordion of the ingredients page fetches its slice per opened row).
export const listInventoryByIngredient = (ingredientId: number) =>
  apiFetch<Inventory[]>(`${RESOURCE}?ingredientId=${ingredientId}`);

// GET /api/inventory?like=flour → offers whose ingredient name contains
// "flour" (server caps at 20)
export const getInventoryByLike = (name: string) =>
  apiFetch<Inventory[]>(`${RESOURCE}?like=${encodeURIComponent(name)}`);

// GET /api/inventory/{id}
export const getInventory = (id: number) =>
  apiFetch<Inventory>(`${RESOURCE}/${id}`);

// POST /api/inventory → 201
export const createInventory = (data: CreateInventory) =>
  apiMutation<Inventory>(RESOURCE, {
    method: "POST",
    body: data,
    invalidates: OFFER_IMPACT,
  });

// PATCH /api/inventory/{id} → updates only the fields sent
export const updateInventory = (id: number, data: Partial<CreateInventory>) =>
  apiMutation<Inventory>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: data,
    invalidates: OFFER_IMPACT,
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
  apiMutation<void>(`${RESOURCE}/${id}`, {
    method: "DELETE",
    invalidates: [["inventory"], ["ingredients"], ["recipes"], ["products"]],
  });
