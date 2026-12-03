import { z } from "zod";
import type { Unit } from "@/features/units";

/* ---------- Entity ---------- */
export interface IngredientRef {
  id: number;
  name: string;
}

export interface Inventory {
  id: number;
  name: string;
  price: number;
  stock: number;
  ingredientId: number;
  ingredient: IngredientRef;
  packageQuantity: number;
  unitId: number;
  unit: Unit;
}

export interface CreateInventory {
  name: string;
  price: number;
  stock: number;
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
  name: z.string().trim().min(1, "Invalid name").max(80, "Maximum 80 characters"),
  price: z.coerce.number().nonnegative("Invalid price"),
  stock: z.coerce.number().int("Invalid stock").nonnegative("Invalid stock"),
  ingredientId: z.coerce.number().int("Select an ingredient").positive("Select an ingredient"),
  packageQuantity: z.coerce.number().positive("Package quantity must be > 0"),
  unitId: z.coerce.number().int("Select a unit").positive("Select a unit"),
});

export type InventoryFormInput = z.input<typeof inventorySchema>;
export type InventoryFormValues = z.output<typeof inventorySchema>;
