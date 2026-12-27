import { describe, expect, it, vi } from "vitest";
import type { Recipe } from "@/features/recipes/types/recipes.types";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import type { Unit } from "@/features/units";
import { importProducts } from "../api/products.api";
import {
  buildProductImports,
  runProductImport,
  type ProductImportContext,
} from "./importProducts";
import type { ProductImportRows } from "./parseProductsFile";

vi.mock("../api/products.api", () => ({
  importProducts: vi.fn(),
}));

const gram: Unit = {
  id: 2,
  name: "Gram",
  abbreviation: "g",
  baseMultiplier: 1,
  unitType: "MASS",
  isPrimary: true,
};

const portion: Unit = {
  id: 7,
  name: "Portión",
  abbreviation: "porc",
  baseMultiplier: 1,
  unitType: "UNITS",
  isPrimary: true,
};

const ceviche: Recipe = {
  id: 10,
  name: "Classic Ceviche",
  description: "Fresh fish",
  servingSize: 2,
  level: "Easy",
  tags: ["fish"],
  ingredients: [],
  steps: [],
  totalPrice: 7,
  pricePerServing: 3.5,
  totalDurationMin: 0,
};

const rice: Ingredient = {
  id: 3,
  name: "Rice",
  stock: 10000,
  unitId: gram.id,
  unit: gram,
  pricePerUnit: 0.0015,
  presentationCount: 2,
};

const rows = (overrides: Partial<ProductImportRows> = {}): ProductImportRows => ({
  products: [],
  items: [],
  ...overrides,
});

const ctx = (
  overrides: Partial<ProductImportContext> = {},
): ProductImportContext => ({
  recipes: [ceviche],
  ingredients: [rice],
  units: [gram, portion],
  labels: { products: "products.csv", items: "products_items.csv" },
  ...overrides,
});

describe("buildProductImports", () => {
  it("groups item rows into their product and resolves references by name", () => {
    const pending = buildProductImports(
      rows({
        products: [
          { id: "1", code: "100", name: "Ceviche combo", price: "9.90" },
        ],
        items: [
          {
            product_code: "100",
            product_name: "Ceviche combo",
            line_type: "recipe",
            item: "Classic Ceviche",
            quantity: "2",
            unit_price: "4.95",
            line_total: "9.90",
          },
          {
            product_code: "100",
            product_name: "Ceviche combo",
            line_type: "ingredient",
            item: "Rice",
            quantity: "5000",
            unit_price: "0.0015",
            line_total: "7.50",
          },
        ],
      }),
      ctx(),
    );

    expect(pending).toEqual([
      {
        code: "100",
        name: "Ceviche combo",
        items: [
          {
            // A recipe line is measured in the primary unit of type UNITS.
            lineType: "recipe",
            recipeId: ceviche.id,
            ingredientId: 0,
            quantity: 2,
            unitId: portion.id,
          },
          {
            // An ingredient line uses the ingredient's own unit.
            lineType: "ingredient",
            recipeId: 0,
            ingredientId: rice.id,
            quantity: 5000,
            unitId: gram.id,
          },
        ],
      },
    ]);
  });

  it("infers the line type when it is not informed", () => {
    const pending = buildProductImports(
      rows({
        products: [{ name: "Fish plate" }],
        items: [{ product_name: "Fish plate", item: "Classic Ceviche" }],
      }),
      ctx(),
    );

    expect(pending[0].items[0]).toMatchObject({
      lineType: "recipe",
      recipeId: ceviche.id,
      quantity: 1,
      unitId: portion.id,
    });
  });

  it("reports the row of an item whose product is unknown", () => {
    expect(() =>
      buildProductImports(
        rows({
          products: [{ name: "Known combo" }],
          items: [{ product_name: "Ghost combo", item: "Classic Ceviche" }],
        }),
        ctx(),
      ),
    ).toThrow('Row 1 (products_items.csv): unknown product "Ghost combo"');
  });

  it("reports the row of an unknown item", () => {
    expect(() =>
      buildProductImports(
        rows({
          products: [{ name: "Known combo" }],
          items: [{ product_name: "Known combo", item: "Ghost" }],
        }),
        ctx(),
      ),
    ).toThrow('Row 1 (products_items.csv): unknown item "Ghost"');
  });

  it("rejects a product without items", () => {
    expect(() =>
      buildProductImports(
        rows({ products: [{ name: "Empty bundle" }] }),
        ctx(),
      ),
    ).toThrow('"Empty bundle": no items found for this product');
  });

  it("rejects an invalid quantity with the row number", () => {
    expect(() =>
      buildProductImports(
        rows({
          products: [{ name: "Combo" }],
          items: [
            { product_name: "Combo", item: "Classic Ceviche", quantity: "-2" },
          ],
        }),
        ctx(),
      ),
    ).toThrow('Row 1 (products_items.csv): invalid quantity "-2"');
  });
});

describe("runProductImport", () => {
  it("sends the whole batch in ONE request, with a unitId per line", async () => {
    vi.mocked(importProducts).mockResolvedValue({
      imported: 1,
      updated: 1,
      skipped: 1,
    });

    const rowsWithTwoProducts = rows({
      products: [
        { id: "1", code: "100", name: "Ceviche combo", price: "9.90" },
        { id: "2", name: "Fish plate" },
      ],
      items: [
        {
          product_code: "100",
          product_name: "Ceviche combo",
          line_type: "recipe",
          item: "Classic Ceviche",
          quantity: "2",
        },
        {
          product_name: "Fish plate",
          line_type: "ingredient",
          item: "Rice",
          quantity: "500",
        },
      ],
    });

    const result = await runProductImport(rowsWithTwoProducts, ctx());

    // One call for the whole file — never a per-row loop.
    expect(importProducts).toHaveBeenCalledTimes(1);
    expect(importProducts).toHaveBeenCalledWith([
      {
        code: "100",
        name: "Ceviche combo",
        items: [
          {
            lineType: "recipe",
            recipeId: ceviche.id,
            ingredientId: 0,
            quantity: 2,
            unitId: portion.id,
          },
        ],
      },
      {
        name: "Fish plate",
        items: [
          {
            lineType: "ingredient",
            recipeId: 0,
            ingredientId: rice.id,
            quantity: 500,
            unitId: gram.id,
          },
        ],
      },
    ]);
    // The counts come back from the server, not from the client.
    expect(result).toEqual({ imported: 1, updated: 1, skipped: 1 });
  });

  it("does not call the API when the file fails validation", async () => {
    await expect(
      runProductImport(
        rows({
          products: [{ name: "Empty bundle" }],
        }),
        ctx(),
      ),
    ).rejects.toThrow('"Empty bundle": no items found for this product');
    expect(importProducts).not.toHaveBeenCalled();
  });
});
