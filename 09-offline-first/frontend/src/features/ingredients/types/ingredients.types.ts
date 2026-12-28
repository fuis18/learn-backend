import { z } from "zod";
import type { Unit } from "@/features/units";
import type { Inventory } from "@/features/inventory";

/* ---------- Entity ---------- */
/** The ingredient is the canonical item recipes and products point to. It
 * carries the on-hand stock, measured in its own base unit, and its price
 * is not stored: unitCost is derived from the inventory offers that
 * contain the ingredient, taking the cheapest price per base unit of the
 * ingredient's unit type. */
export interface Ingredient {
  id: number;
  name: string;
  stock: number;
  unitId: number;
  unit: Unit;
  unitCost: number;
}

export interface CreateIngredient {
  name: string;
  stock: number;
  unitId: number;
}

export type UpdateIngredient = Partial<CreateIngredient>;

/* ---------- Bulk import (POST /api/ingredients with { values }) ---------- */

/** One purchase presentation nested in an import row. */
export interface IngredientImportPresentation {
  price: number;
  packageQuantity: number;
  unitId: number;
}

/**
 * One import row: a new ingredient (name, stock, unitId) or an existing
 * target (id) whose `presentations` are added.
 */
export interface IngredientImportItem {
  id?: number;
  name?: string;
  stock?: number;
  unitId?: number;
  presentations?: IngredientImportPresentation[];
}

export interface IngredientImportResult {
  imported: number;
  skipped: number;
}

/** POST /api/ingredients/{id}/stock: how much to add, measured in unitId
 * (the ingredient's own unit when absent). */
export interface StockInput {
  quantity: number;
  unitId?: number;
}

export interface IngredientsTableProps {
  data: Ingredient[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
  /** The purchase offers catalog; each expanded row shows the slice of the
   *  ingredient it belongs to. */
  inventory?: Inventory[];
  inventoryLoading?: boolean;
  inventoryFetching?: boolean;
  inventoryError?: Error | null;
  onInventoryRetry?: () => void;
}

/* ---------- Validation ---------- */
export const ingredientSchema = z.object({
  name: z.string().trim().min(1, "Name is required").max(80, "Maximum 80 characters"),
  stock: z.coerce.number().nonnegative("Invalid stock"),
  unitId: z.coerce.number().int("Invalid unit").positive("Select a unit"),
});

export type IngredientFormInput = z.input<typeof ingredientSchema>;
export type IngredientFormValues = z.output<typeof ingredientSchema>;

export const stockSchema = z.object({
  quantity: z.coerce.number().positive("Quantity must be > 0"),
  unitId: z.coerce.number().int().nonnegative(),
});

export type StockFormInput = z.input<typeof stockSchema>;
export type StockFormValues = z.output<typeof stockSchema>;
