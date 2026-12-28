import { z } from "zod";
import type { UnitType } from "@/features/units";

export interface ProductsTableProps {
  data: Product[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/* ---------- Entity ---------- */
// A product is a bundle (package): a header (code + name) plus a list of
// items, each pointing to a recipe (a plate) or an ingredient (a sellable
// unit, like a soda: bought by quantity, sold by the unit). Price is
// derived: the sum of the line costs of its items. The registry and sales
// slices keep working because the product still exposes code, name and a
// (derived) price.
export interface ProductItem {
  id: number;
  lineType: "recipe" | "ingredient";
  recipeId: number;
  recipeName?: string;
  ingredientId: number;
  ingredientName?: string;
  quantity: number;
  unitId: number;
  unitAbbreviation?: string;
  unitPrice: number;
  lineTotal: number;
}

export interface Product {
  id: number;
  code: string;
  name: string;
  items: ProductItem[];
  price: number;
  stock: number;
}

export interface ProductItemInput {
  lineType: "recipe" | "ingredient";
  recipeId: number;
  ingredientId: number;
  quantity: number;
  unitId: number;
}

/* ---------- Bulk import (POST /api/products with { values }) ---------- */

/** Counts returned by the import endpoint (all or nothing). */
export interface ImportResult {
  imported: number;
  updated: number;
  skipped: number;
}

export interface CreateProduct {
  code?: string;
  name: string;
  items: ProductItemInput[];
}

export interface UpdateProduct {
  name: string;
  items: ProductItemInput[];
}

/* ---------- Validation ---------- */
const optionalCode = z.preprocess(
  (value) => (value === "" || value === null ? undefined : value),
  z.string().trim().regex(/^\d+$/, "Invalid code").optional(),
);

const itemSchema = z.object({
  lineType: z.enum(["recipe", "ingredient"]),
  recipeId: z.coerce.number().int().nonnegative(),
  ingredientId: z.coerce.number().int().nonnegative(),
  quantity: z.coerce.number().positive("Quantity must be > 0"),
  unitId: z.coerce.number().int().positive("Unit is required"),
});

export const productSchema = z.object({
  code: optionalCode,
  name: z.string().min(3, "Invalid name").max(30, "Maximum 30 characters"),
  items: z.array(itemSchema).min(1, "Add at least one item"),
});

export type ProductFormInput = z.input<typeof productSchema>;
export type ProductFormValues = z.output<typeof productSchema>;

/* ---------- Combobox option ---------- */
// A unified search result: a recipe (a plate) or an ingredient (a sellable
// unit) the user can pick to add a line to a bundle. price is the unit
// price the line will use (the recipe total or the ingredient's current
// unit cost, its cheapest offer per base unit).
export interface PackageOption {
  type: "recipe" | "ingredient";
  id: number;
  name: string;
  price: number;
  unitId?: number;
  unitType?: UnitType;
}
