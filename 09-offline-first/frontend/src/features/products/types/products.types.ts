import { z } from "zod";

export interface ProductsTableProps {
  data: Product[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/* ---------- Entity ---------- */
// A product is a bundle (package): a header (code + name) plus a list of
// items, each pointing to a recipe (a plate) or an inventory presentation
// (a pack of sodas). Price is derived: the sum of (unitPrice × quantity) of
// its items. The registry and sales slices keep working because the product
// still exposes code, name and a (derived) price.
export interface ProductItem {
  id: number;
  lineType: "recipe" | "inventory";
  recipeId: number;
  recipeName?: string;
  inventoryId: number;
  inventoryName?: string;
  quantity: number;
  unitPrice: number;
  lineTotal: number;
}

export interface Product {
  id: number;
  code: string;
  name: string;
  items: ProductItem[];
  price: number;
}

export interface ProductItemInput {
  lineType: "recipe" | "inventory";
  recipeId: number;
  inventoryId: number;
  quantity: number;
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
  lineType: z.enum(["recipe", "inventory"]),
  recipeId: z.coerce.number().int().nonnegative(),
  inventoryId: z.coerce.number().int().nonnegative(),
  quantity: z.coerce.number().positive("Quantity must be > 0"),
});

export const productSchema = z.object({
  code: optionalCode,
  name: z.string().min(3, "Invalid name").max(30, "Maximum 30 characters"),
  items: z.array(itemSchema).min(1, "Add at least one item"),
});

export type ProductFormInput = z.input<typeof productSchema>;
export type ProductFormValues = z.output<typeof productSchema>;

/* ---------- Combobox option ---------- */
// A unified search result: a recipe or an inventory presentation the user can
// pick to add a line to a bundle. price is the unit price the line will use.
export interface PackageOption {
  type: "recipe" | "inventory";
  id: number;
  name: string;
  price: number;
}
