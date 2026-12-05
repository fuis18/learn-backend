import { describe, expect, it } from "vitest";
import type { Recipe } from "@/features/recipes/types/recipes.types";
import type { Inventory } from "@/features/inventory/types/inventory.types";
import type { Unit } from "@/features/units";
import type { Product } from "../types/products.types";
import { buildProductImports, type ProductImportContext } from "./importProducts";
import type { ProductImportRows } from "./parseProductsFile";

const gram: Unit = {
  id: 2,
  name: "Gram",
  abbreviation: "g",
  baseMultiplier: 1,
  unitType: "MASS",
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

const riceSack: Inventory = {
  id: 3,
  name: "Rice sack 5 kg",
  price: 7.5,
  stock: 10,
  ingredientId: 1,
  ingredient: { id: 1, name: "Rice" },
  packageQuantity: 5,
  unitId: gram.id,
  unit: gram,
  supplierId: null,
  supplier: null,
};

const rows = (overrides: Partial<ProductImportRows> = {}): ProductImportRows => ({
  products: [],
  items: [],
  ...overrides,
});

const ctx = (
  overrides: Partial<ProductImportContext> = {},
): ProductImportContext => ({
  currentData: [],
  recipes: [ceviche],
  inventory: [riceSack],
  labels: { products: "products.csv", items: "products_items.csv" },
  ...overrides,
});

describe("buildProductImports", () => {
  it("groups item rows into their product and resolves references by name", () => {
    const { pending, skipped } = buildProductImports(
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
            line_type: "inventory",
            item: "Rice sack 5 kg",
            quantity: "1",
            unit_price: "0",
            line_total: "0",
          },
        ],
      }),
      ctx(),
    );

    expect(skipped).toBe(0);
    expect(pending).toEqual([
      {
        code: "100",
        name: "Ceviche combo",
        items: [
          {
            lineType: "recipe",
            recipeId: ceviche.id,
            inventoryId: 0,
            quantity: 2,
          },
          {
            lineType: "inventory",
            recipeId: 0,
            inventoryId: riceSack.id,
            quantity: 1,
          },
        ],
      },
    ]);
  });

  it("infers the line type when it is not informed", () => {
    const { pending } = buildProductImports(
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
    });
  });

  it("skips products that already exist", () => {
    const existing: Product = {
      id: 50,
      code: "100",
      name: "Old combo",
      items: [],
      price: 1,
    };

    const { pending, skipped } = buildProductImports(
      rows({
        products: [
          { name: "Old combo" },
          { name: "New combo" },
        ],
        items: [{ product_name: "New combo", item: "Classic Ceviche" }],
      }),
      ctx({ currentData: [existing] }),
    );

    expect(skipped).toBe(1);
    expect(pending).toHaveLength(1);
    expect(pending[0].name).toBe("New combo");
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
