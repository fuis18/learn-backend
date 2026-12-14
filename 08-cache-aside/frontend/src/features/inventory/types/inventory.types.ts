import { z } from "zod";
import type { Unit } from "@/features/units";

/* ---------- Entity ---------- */
export interface IngredientRef {
  id: number;
  name: string;
}

// A purchase presentation of an ingredient. There is no name and no stock of
// its own: the label the UI shows ("Rice — 5 kg") is derived server-side from
// the ingredient and the package, and the stock lives on the ingredient.
export interface Inventory {
  id: number;
  name: string;
  price: number;
  ingredientId: number;
  ingredient: IngredientRef;
  packageQuantity: number;
  unitId: number;
  unit: Unit;
}

export interface CreateInventory {
  price: number;
  ingredientId: number;
  packageQuantity: number;
  unitId: number;
}

export interface InventoryTableProps {
  data: Inventory[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/* ---------- Validation ---------- */
export const inventorySchema = z.object({
  price: z.coerce.number().nonnegative("Invalid price"),
  ingredientId: z.coerce.number().int("Select an ingredient").positive("Select an ingredient"),
  packageQuantity: z.coerce.number().positive("Package quantity must be > 0"),
  unitId: z.coerce.number().int("Select a unit").positive("Select a unit"),
});

export type InventoryFormInput = z.input<typeof inventorySchema>;
export type InventoryFormValues = z.output<typeof inventorySchema>;
