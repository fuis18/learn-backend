import { apiFetch, apiMutation } from "@/lib/api";
import type {
  CreateProduct,
  ImportItem,
  ImportResult,
  Product,
} from "../types/products.types";

const RESOURCE = "/products";

// GET /api/products
export const listProducts = () => apiFetch<Product[]>(RESOURCE);

// GET /api/products/{id}
export const getProduct = (id: number) =>
  apiFetch<Product>(`${RESOURCE}/${id}`);

// POST /api/products → 201
export const createProduct = (data: CreateProduct) =>
  apiMutation<Product>(RESOURCE, {
    method: "POST",
    body: data,
    invalidates: [["products"]],
  });

// PATCH /api/products/{id} → updates only the fields sent
export const updateProduct = (id: number, data: Partial<CreateProduct>) =>
  apiMutation<Product>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: data,
    invalidates: [["products"]],
  });

// POST /api/products with { values } → 200 with the counts of the whole
// batch. Every row travels in one request: the backend validates the file,
// diffs it against the stored products and writes everything in a single
// transaction (all or nothing).
export const importProducts = (items: ImportItem[]) =>
  apiMutation<ImportResult>(RESOURCE, {
    method: "POST",
    body: { values: items },
    invalidates: [["products"]],
  });

// Lookups run in SQL on the backend (?code=, ?name=, ?like=): only the
// matching products travel over the wire instead of the whole list.
// They resolve to undefined/[] when there is no match.

// GET /api/products?code=123 → exact match, undefined when no match
export const getProductByCode = async (code: string) => {
  const products = await apiFetch<Product[]>(
    `${RESOURCE}?code=${encodeURIComponent(code)}`,
  );
  return products[0];
};

// GET /api/products?name=Coca → exact match (case-insensitive), undefined when no match
export const getProductByName = async (name: string) => {
  const products = await apiFetch<Product[]>(
    `${RESOURCE}?name=${encodeURIComponent(name)}`,
  );
  return products[0];
};

// GET /api/products?like=co → products whose name contains "co" (server caps at 20)
export const getProductByLike = (name: string) =>
  apiFetch<Product[]>(`${RESOURCE}?like=${encodeURIComponent(name)}`);

// DELETE /api/products/{id} → 204
export const deleteProduct = (id: number) =>
  apiMutation<void>(`${RESOURCE}/${id}`, {
    method: "DELETE",
    invalidates: [["products"]],
  });
