import type { Recipe } from "@/features/recipes/types/recipes.types";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import {
  formatImportError,
  isBlankRow,
  pick,
  rowError,
} from "@/lib/importFile";
import {
  productSchema,
  type CreateProduct,
  type Product,
  type ProductItemInput,
} from "../types/products.types";
import type { ProductImportRows } from "./parseProductsFile";

export interface ProductImportLabels {
  /** Where a row number points, e.g. "products.csv" or "Products sheet". */
  products: string;
  items: string;
}

export interface ProductImportContext {
  currentData: Product[];
  recipes: Recipe[];
  ingredients: Ingredient[];
  labels: ProductImportLabels;
}

export interface ProductImportResult {
  /** Validated products ready to POST, in file order. */
  pending: CreateProduct[];
  skipped: number;
}

const lower = (value: string) => value.trim().toLowerCase();

/**
 * Turns the two export tables into products ready to create. Everything is
 * resolved and validated before a single POST happens, so a bad row can never
 * leave a half-imported catalog behind. Failures carry the row number and the
 * table they came from.
 *
 * Item rows are resolved by name: a recipe row against the recipe catalog, an
 * ingredient row against the ingredient catalog. The quantity of an
 * ingredient line is in the ingredient's base unit.
 */
export function buildProductImports(
  rows: ProductImportRows,
  ctx: ProductImportContext,
): ProductImportResult {
  const recipesByName = new Map(
    ctx.recipes.map((recipe) => [lower(recipe.name), recipe]),
  );
  const ingredientsByName = new Map(
    ctx.ingredients.map((item) => [lower(item.name), item]),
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

    draft.items.push({
      lineType,
      recipeId: lineType === "recipe" ? referenceId : 0,
      ingredientId: lineType === "ingredient" ? referenceId : 0,
      quantity,
    });
  });

  const seenNames = new Set(
    ctx.currentData.map((product) => lower(product.name)),
  );
  const seenCodes = new Set(
    ctx.currentData.map((product) => product.code).filter(Boolean),
  );

  const pending: CreateProduct[] = [];
  let skipped = 0;

  for (const draft of byName.values()) {
    const key = lower(draft.name);
    if (seenNames.has(key) || (draft.code && seenCodes.has(draft.code))) {
      skipped++;
      continue;
    }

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

    seenNames.add(key);
    if (draft.code) seenCodes.add(draft.code);
    pending.push(parsed.data);
  }

  return { pending, skipped };
}
