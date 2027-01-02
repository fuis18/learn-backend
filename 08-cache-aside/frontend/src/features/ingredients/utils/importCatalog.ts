import type { Unit } from "@/features/units";
import type { Inventory } from "@/features/inventory/types/inventory.types";
import {
  formatImportError,
  isBlankRow,
  pick,
  rowError,
} from "@/lib/importFile";
import {
  ingredientSchema,
  type CreateIngredient,
  type Ingredient,
} from "../types/ingredients.types";
import { inventorySchema } from "@/features/inventory/types/inventory.types";
import type { CatalogImportRows } from "./parseCatalogFile";

export interface CatalogImportLabels {
  /** Where a row number points, e.g. "ingredients.csv" or "Ingredients sheet". */
  ingredients: string;
  inventory: string;
}

export interface CatalogImportContext {
  currentIngredients: Ingredient[];
  currentInventory: Inventory[];
  units: Unit[];
  labels: CatalogImportLabels;
}

/**
 * An ingredient a presentation row points at: `existing` when it is already
 * in the catalog, `new` (by lowercased name) when this same import is the
 * one creating it.
 */
export type IngredientTarget =
  | { kind: "existing"; id: number }
  | { kind: "new"; name: string };

export interface PendingPresentation {
  target: IngredientTarget;
  price: number;
  packageQuantity: number;
  unitId: number;
}

export interface CatalogImportResult {
  /** Validated ingredients ready to POST, in file order. */
  pendingIngredients: CreateIngredient[];
  /** Validated presentations, in file order (their ingredient comes last). */
  pendingPresentations: PendingPresentation[];
  skippedIngredients: number;
  skippedPresentations: number;
}

const lower = (value: string) => value.trim().toLowerCase();

const targetKey = (target: IngredientTarget) =>
  target.kind === "existing" ? `id:${target.id}` : `name:${target.name}`;

/**
 * Turns the two export tables into rows ready to create. Everything is
 * resolved and validated before a single POST happens, so a bad row can never
 * leave a half-imported catalog behind. Failures carry the row number and the
 * table they came from.
 *
 * Ingredients come first: a presentation may name an ingredient that only
 * this import creates, so its target travels as a name and the dialog fills
 * in the id the POST returns. Duplicates are skipped (an ingredient by name,
 * a presentation by ingredient + package + unit).
 */
export function buildCatalogImports(
  rows: CatalogImportRows,
  ctx: CatalogImportContext,
): CatalogImportResult {
  const { units } = ctx;

  const byIdOrName = (value: string): Unit | undefined =>
    /^\d+$/.test(value)
      ? units.find((item) => item.id === Number(value))
      : units.find(
          (item) =>
            item.abbreviation.toLowerCase() === value.toLowerCase() ||
            item.name.toLowerCase() === value.toLowerCase(),
        );

  /* ---------- Ingredients ---------- */

  const seenNames = new Set(ctx.currentIngredients.map((i) => lower(i.name)));
  const pendingIngredients: CreateIngredient[] = [];
  let skippedIngredients = 0;

  rows.ingredients.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${ctx.labels.ingredients})`;
    const name = pick(row, "name");

    // The unit can arrive as an id (unitId), as an abbreviation or name
    // (g, ml, Gram...), or as a unit type (MASS, VOLUME, UNITS), in
    // which case the primary unit of that type is used.
    const unitValue = pick(
      row,
      "unitId",
      "unit",
      "primaryUnit",
      "primary_unit",
      "baseUnit",
      "base_unit",
    );
    const typeValue = pick(row, "unitType", "unit_type", "type");

    const unit =
      byIdOrName(unitValue) ??
      units.find((item) => item.unitType === typeValue && item.isPrimary);

    if (!unit) {
      throw rowError(
        label,
        `unknown unit "${unitValue || typeValue}" for ${name || "this row"}`,
      );
    }

    // Ingredients are always defined in the primary unit of their type:
    // every other unit of the type (kg, lb, cup...) is for inventory
    // presentations and recipe lines.
    if (!unit.isPrimary) {
      throw rowError(
        label,
        `"${unit.abbreviation}" is not a primary unit. Ingredients are created in the base unit of their type (g, ml, unit).`,
      );
    }

    const parsed = ingredientSchema.safeParse({
      name,
      // An absent or empty stock column means "starts empty".
      stock: pick(row, "stock") || 0,
      unitId: unit.id,
    });
    if (!parsed.success) {
      throw rowError(label, formatImportError(parsed.error, "invalid row"));
    }

    const key = lower(parsed.data.name);
    if (seenNames.has(key)) {
      skippedIngredients++;
      return;
    }

    seenNames.add(key);
    pendingIngredients.push(parsed.data);
  });

  /* ---------- Presentations ---------- */

  const existingByName = new Map(
    ctx.currentIngredients.map((item) => [lower(item.name), item]),
  );
  const pendingByName = new Map(
    pendingIngredients.map((item) => [lower(item.name), item]),
  );

  const seenPresentations = new Set(
    ctx.currentInventory.map((item) =>
      targetKey({ kind: "existing", id: item.ingredientId }) +
      `|${item.packageQuantity}|${item.unitId}`,
    ),
  );
  const pendingPresentations: PendingPresentation[] = [];
  let skippedPresentations = 0;

  // id → name from the ingredients table of the same file: an inventory row
  // that only carries `ingredientId` can still be resolved by name when its
  // ingredient is one this import creates (their final ids don't exist yet).
  const ingredientNameByFileId = new Map<number, string>();
  for (const row of rows.ingredients) {
    const id = pick(row, "id");
    const name = pick(row, "name");
    if (/^\d+$/.test(id) && name) {
      ingredientNameByFileId.set(Number(id), lower(name));
    }
  }

  rows.inventory.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${ctx.labels.inventory})`;

    // The name wins over the id: an export carries both columns, but its ids
    // only resolve while the catalog still holds the rows they came from.
    // After a restore (empty catalog, ids reassigned) picking `ingredientId`
    // first failed with `unknown ingredient "<number>"` even though
    // `ingredientName` was right there. `importRecipes` resolves the same way.
    const nameValue = pick(
      row,
      "ingredient",
      "ingredientName",
      "ingredient_name",
    );
    const idValue = pick(row, "ingredientId");
    const ingredientValue =
      nameValue ||
      (/^\d+$/.test(idValue)
        ? (ingredientNameByFileId.get(Number(idValue)) ?? idValue)
        : idValue);

    const existing =
      existingByName.get(lower(ingredientValue)) ??
      (/^\d+$/.test(ingredientValue)
        ? ctx.currentIngredients.find((i) => i.id === Number(ingredientValue))
        : undefined);
    const fresh = existing
      ? undefined
      : pendingByName.get(lower(ingredientValue));

    if (!existing && !fresh) {
      throw rowError(label, `unknown ingredient "${ingredientValue}"`);
    }

    const target: IngredientTarget = existing
      ? { kind: "existing", id: existing.id }
      : { kind: "new", name: lower(fresh!.name) };

    // Same id-then-name robustness for the unit: a stale `unitId` falls back
    // to the abbreviation/name the export writes in the `unit` column.
    const unit =
      byIdOrName(pick(row, "unitId", "unit")) ?? byIdOrName(pick(row, "unit"));
    const parsed = inventorySchema.safeParse({
      price: pick(row, "price"),
      // Validated, but not taken from here: a presentation of an ingredient
      // created by this import has no id yet, so the target travels alone.
      ingredientId: existing?.id ?? 1,
      packageQuantity:
        pick(row, "packageQuantity", "package_quantity", "quantity") || 1,
      unitId: unit?.id ?? (existing ?? fresh)!.unitId,
    });
    if (!parsed.success) {
      throw rowError(label, formatImportError(parsed.error, "invalid row"));
    }

    const key = `${targetKey(target)}|${parsed.data.packageQuantity}|${parsed.data.unitId}`;
    if (seenPresentations.has(key)) {
      skippedPresentations++;
      return;
    }

    seenPresentations.add(key);
    pendingPresentations.push({
      target,
      price: parsed.data.price,
      packageQuantity: parsed.data.packageQuantity,
      unitId: parsed.data.unitId,
    });
  });

  return {
    pendingIngredients,
    pendingPresentations,
    skippedIngredients,
    skippedPresentations,
  };
}
