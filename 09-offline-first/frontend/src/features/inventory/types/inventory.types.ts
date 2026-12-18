import { z } from "zod";
import type { Unit } from "@/features/units";

/* ---------- Entity ---------- */
export interface IngredientRef {
  id: number;
  name: string;
}

/** The supplier that sells an offer. Every offer belongs to one. */
export interface SupplierRef {
  id: number;
  name: string;
}

// A purchase offer of an ingredient: what a supplier sells of it — the
// amount a package contains (in any unit of the ingredient's type) and the
// price of that package. There is no name and no stock of its own: the label
// the UI shows ("Rice — 5 kg") is derived server-side from the ingredient
// and the package, and the stock lives on the ingredient.
export interface Inventory {
  id: number;
  name: string;
  price: number;
  ingredientId: number;
  ingredient: IngredientRef;
  supplierId: number;
  supplier: SupplierRef;
  packageQuantity: number;
  unitId: number;
  unit: Unit;
}

export interface CreateInventory {
  price: number;
  ingredientId: number;
  supplierId: number;
  packageQuantity: number;
  /** Omitted, it falls back to the ingredient's own unit. */
  unitId?: number;
}

/** Which page hosts the offers table. The ingredients page shows who sells
 *  each offer, the suppliers page what each offer sells instead. */
export type InventoryVariant = "ingredient" | "supplier";

export interface InventoryTableProps {
  data: Inventory[];
  /** Decides the columns: see InventoryVariant. */
  variant: InventoryVariant;
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/* ---------- Quote ---------- */
/** One offer evaluated for the desired quantity: how many packages buying
 * would take, what it costs, how much arrives (Amount, in the ingredient's
 * unit) and what is left over. Score = total price + the leftover valued at
 * that offer's unit price: the balance the winner minimizes. */
export interface QuoteCandidate {
  id: number;
  supplier: SupplierRef;
  packageQuantity: number;
  unit: string;
  price: number;
  packages: number;
  amount: number;
  total: number;
  leftover: number;
  leftoverValue: number;
  score: number;
  best: boolean;
}

/** GET /api/inventory/quote: the ingredient, the needed quantity (in the
 * ingredient's unit) and every offer that can supply it, ordered by score
 * with the winner flagged. */
export interface Quote {
  ingredientId: number;
  ingredientName: string;
  needed: number;
  unit: string;
  candidates: QuoteCandidate[];
}

/* ---------- Validation ---------- */
export const inventorySchema = z.object({
  supplierId: z.coerce.number().int("Select a supplier").positive("Select a supplier"),
  ingredientId: z.coerce.number().int("Select an ingredient").positive("Select an ingredient"),
  packageQuantity: z.coerce.number().positive("Package quantity must be > 0"),
  unitId: z.coerce.number().int().nonnegative(),
  price: z.coerce.number().nonnegative("Invalid price"),
});

export type InventoryFormInput = z.input<typeof inventorySchema>;
export type InventoryFormValues = z.output<typeof inventorySchema>;
