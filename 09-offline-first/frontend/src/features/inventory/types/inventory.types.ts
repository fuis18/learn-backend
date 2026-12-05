import { z } from "zod";
import type { Unit } from "@/features/units";

/* ---------- Entity ---------- */
export interface IngredientRef {
  id: number;
  name: string;
}

/** The supplier of a quoted presentation. */
export interface SupplierRef {
  id: number;
  name: string;
}

/** One stock row: a name, the ingredient it holds and the accumulated
 * quantity in the ingredient's own unit (the "Quantity / unit" pair the
 * page shows — additions in other units are converted into it). */
export interface Inventory {
  id: number;
  name: string;
  ingredientId: number;
  ingredient: IngredientRef;
  quantity: number;
  unitId: number;
  unit: Unit;
}

export interface CreateInventory {
  name: string;
  ingredientId: number;
  /** Opening quantity, measured in unitId (the ingredient's unit when 0). */
  quantity?: number;
  unitId?: number;
}

export interface InventoryTableProps {
  data: Inventory[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/* ---------- Stock addition ---------- */
/** POST /api/inventory/{id}/stock: how much to add, in unitId (the
 * ingredient's own unit when 0/absent). */
export interface StockInput {
  quantity: number;
  unitId?: number;
}

/* ---------- Quote ---------- */
/** One presentation evaluated for the desired quantity: how many packages
 * buying would take, what it costs, how much arrives (Amount, in the
 * ingredient's unit) and what is left over. Score = total price + the
 * leftover valued at that presentation's unit price: the balance the
 * winner minimizes. */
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
 * ingredient's unit) and every presentation that can supply it, ordered by
 * score with the winner flagged. */
export interface Quote {
  ingredientId: number;
  ingredientName: string;
  needed: number;
  unit: string;
  candidates: QuoteCandidate[];
}

/* ---------- Validation ---------- */
export const inventorySchema = z.object({
  name: z.string().trim().min(1, "Invalid name").max(80, "Maximum 80 characters"),
  ingredientId: z.coerce.number().int("Select an ingredient").positive("Select an ingredient"),
  quantity: z.coerce.number().nonnegative("Invalid quantity"),
  unitId: z.coerce.number().int().nonnegative(),
});

export type InventoryFormInput = z.input<typeof inventorySchema>;
export type InventoryFormValues = z.output<typeof inventorySchema>;

export const stockSchema = z.object({
  quantity: z.coerce.number().positive("Quantity must be > 0"),
  unitId: z.coerce.number().int().positive("Select a unit"),
});

export type StockFormInput = z.input<typeof stockSchema>;
export type StockFormValues = z.output<typeof stockSchema>;
