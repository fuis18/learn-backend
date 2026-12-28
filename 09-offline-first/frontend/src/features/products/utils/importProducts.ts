import type { Recipe } from "@/features/recipes/types/recipes.types";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import type { Unit } from "@/features/units";
import { createProduct } from "../api/products.api";
import {
  formatImportError,
  isBlankRow,
  pick,
  rowError,
} from "@/lib/importFile";
import {
  productSchema,
  type CreateProduct,
  type ImportResult,
  type ProductItemInput,
} from "../types/products.types";
import type { ProductImportRows } from "./parseProductsFile";

export interface ProductImportLabels {
  /** Where a row number points, e.g. "products.csv" or "Products sheet". */
  products: string;
  items: string;
}

export interface ProductImportContext {
  recipes: Recipe[];
  ingredients: Ingredient[];
  /** Units catalog: recipe lines bind to the primary unit of type UNITS. */
  units: Unit[];
  labels: ProductImportLabels;
}

const lower = (value: string) => value.trim().toLowerCase();

/**
 * Turns the two export tables into products ready to send. Everything is
 * resolved and validated before the single POST happens, so a bad row can
 * never leave a half-imported catalog behind. Failures carry the row number
 * and the table they came from.
 *
 * Item rows are resolved by name: a recipe row against the recipe catalog, an
 * ingredient row against the ingredient catalog. Every line also gets its
 * unitId: an ingredient line uses the ingredient's own unit, a recipe line
 * the primary unit of type UNITS (porciones/cantidad).
 *
 * Every validated product travels, even one that already exists: the
 * endpoint upserts by code (else name) and answers with the
 * imported/updated/skipped counts of the batch.
 */
export function buildProductImports(
  rows: ProductImportRows,
  ctx: ProductImportContext,
): CreateProduct[] {
  const recipesByName = new Map(
    ctx.recipes.map((recipe) => [lower(recipe.name), recipe]),
  );
  const ingredientsByName = new Map(
    ctx.ingredients.map((ingredient) => [lower(ingredient.name), ingredient]),
  );
  const unitsPrimary = ctx.units.find(
    (unit) => unit.unitType === "UNITS" && unit.isPrimary,
  );

  interface Draft {
    code?: string;
    name: string;
    items: ProductItemInput[];
  }

  const byName = new Map<string, Draft>();
  const byCode = new Map<string, Draft>();

  rows.products.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${ctx.labels.products})`;

    const name = pick(row, "name");
    if (!name) throw rowError(label, "name is required");

    const key = lower(name);
    if (byName.has(key)) {
      throw rowError(label, `duplicate product name "${name}"`);
    }

    const code = pick(row, "code");
    if (code && byCode.has(code)) {
      throw rowError(label, `duplicate product code "${code}"`);
    }

    const draft: Draft = { code: code || undefined, name, items: [] };
    byName.set(key, draft);
    if (code) byCode.set(code, draft);
  });

  rows.items.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${ctx.labels.items})`;

    const productName = pick(row, "product_name", "product", "product name");
    const productCode = pick(row, "product_code", "code");
    const draft =
      byName.get(lower(productName)) ??
      (productCode ? byCode.get(productCode) : undefined);

    if (!draft) {
      throw rowError(
        label,
        `unknown product "${productName || productCode || "?"}"`,
      );
    }

    const lineTypeValue = pick(row, "line_type", "lineType", "type");
    const itemValue = pick(
      row,
      "item",
      "item_name",
      "name",
      "recipe",
      "ingredient",
    );
    if (!itemValue) throw rowError(label, "item is required");

    const quantityValue = pick(row, "quantity", "qty") || "1";
    const quantity = Number(quantityValue);
    if (!Number.isFinite(quantity) || quantity <= 0) {
      throw rowError(label, `invalid quantity "${quantityValue}"`);
    }

    const wanted = lineTypeValue.trim().toLowerCase();
    let lineType: ProductItemInput["lineType"];
    let referenceId: number;

    const recipe = recipesByName.get(lower(itemValue));
    const ingredient = ingredientsByName.get(lower(itemValue));

    if (wanted === "recipe" || wanted === "ingredient") {
      lineType = wanted;
      const reference = lineType === "recipe" ? recipe : ingredient;
      if (!reference) {
        throw rowError(label, `unknown ${lineType} "${itemValue}"`);
      }
      referenceId = reference.id;
    } else if (wanted) {
      throw rowError(
        label,
        `unknown line type "${lineTypeValue}" (expected recipe or ingredient)`,
      );
    } else if (recipe) {
      lineType = "recipe";
      referenceId = recipe.id;
    } else if (ingredient) {
      lineType = "ingredient";
      referenceId = ingredient.id;
    } else {
      throw rowError(label, `unknown item "${itemValue}"`);
    }

    // The line's unit: the ingredient's own unit on an ingredient line, the
    // primary unit of type UNITS (porciones/cantidad) on a recipe line. The
    // schema reports a missing units catalog as "Select a unit".
    const unitId =
      lineType === "recipe" ? unitsPrimary?.id ?? 0 : ingredient!.unitId;

    draft.items.push({
      lineType,
      recipeId: lineType === "recipe" ? referenceId : 0,
      ingredientId: lineType === "ingredient" ? referenceId : 0,
      quantity,
      unitId,
    });
  });

  const pending: CreateProduct[] = [];

  for (const draft of byName.values()) {
    if (draft.items.length === 0) {
      throw rowError(
        `"${draft.name}"`,
        "no items found for this product (add rows to the items table)",
      );
    }

    const parsed = productSchema.safeParse({
      code: draft.code ?? "",
      name: draft.name,
      items: draft.items,
    });
    if (!parsed.success) {
      throw rowError(
        `"${draft.name}"`,
        formatImportError(parsed.error, "invalid product"),
      );
    }

    pending.push(parsed.data);
  }

  return pending;
}

/**
 * Builds the batch from the two parsed tables and sends it in ONE request:
 * `POST /api/products` with `{ values }` validates the whole batch, upserts by code
 * (else name) and answers with the imported/updated/skipped counts. All or
 * nothing — a single call, never a per-row loop.
 */
export async function runProductImport(
  rows: ProductImportRows,
  ctx: ProductImportContext,
): Promise<ImportResult> {
  return createProduct(buildProductImports(rows, ctx));
}
