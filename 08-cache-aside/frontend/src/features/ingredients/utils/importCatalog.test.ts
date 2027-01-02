import { describe, expect, it } from "vitest";
import type { Unit } from "@/features/units";
import {
  buildCatalogImports,
  type CatalogImportContext,
} from "./importCatalog";
import { parseCatalogCsvFiles, parseCatalogWorkbook } from "./parseCatalogFile";

/* ---------- Units (the committed seeds the dialogs use) ---------- */

const gram: Unit = {
  id: 2,
  name: "Gram",
  abbreviation: "g",
  baseMultiplier: 1,
  unitType: "MASS",
  isPrimary: true,
};

const kilogram: Unit = {
  id: 3,
  name: "Kilogram",
  abbreviation: "kg",
  baseMultiplier: 1000,
  unitType: "MASS",
  isPrimary: false,
};

const milliliter: Unit = {
  id: 6,
  name: "Milliliter",
  abbreviation: "ml",
  baseMultiplier: 1,
  unitType: "VOLUME",
  isPrimary: true,
};

const units = [gram, kilogram, milliliter];

/* ---------- Rows exactly as the export writes them ---------- */

const INGREDIENT_COLUMNS = [
  "id",
  "name",
  "stock",
  "unitId",
  "unit",
  "unit_type",
  "price_per_unit",
  "presentation_count",
] as const;

const INVENTORY_COLUMNS = [
  "id",
  "name",
  "ingredientId",
  "ingredientName",
  "packageQuantity",
  "unitId",
  "unit",
  "price",
] as const;

const ingredientRows = [
  {
    id: 41,
    name: "Rice",
    stock: 1000,
    unitId: gram.id,
    unit: "g",
    unit_type: "MASS",
    price_per_unit: 0.002,
    presentation_count: 1,
  },
  {
    id: 42,
    name: "Vinegar",
    stock: 500,
    unitId: milliliter.id,
    unit: "ml",
    unit_type: "VOLUME",
    price_per_unit: 0.004,
    presentation_count: 1,
  },
];

const inventoryRows = [
  {
    id: 7,
    name: "Rice",
    ingredientId: 41,
    ingredientName: "Rice",
    packageQuantity: 5,
    unitId: kilogram.id,
    unit: "kg",
    price: 7.5,
  },
  {
    id: 8,
    name: "Vinegar",
    ingredientId: 42,
    ingredientName: "Vinegar",
    packageQuantity: 1,
    unitId: milliliter.id,
    unit: "ml",
    price: 1.2,
  },
];

/** The context of a fresh restore: empty catalog, nothing to collide with. */
function emptyCatalogContext(): CatalogImportContext {
  return {
    currentIngredients: [],
    currentInventory: [],
    units,
    labels: { ingredients: "Ingredients sheet", inventory: "Inventory sheet" },
  };
}

type Format = "csv" | "xlsx" | "ods";

/**
 * Feeds the same two tables through the real parsers of each format, so the
 * test covers what a user actually imports (two CSVs, or one workbook).
 */
async function parseExport(
  format: Format,
  ingredients: Record<string, unknown>[],
  inventory: Record<string, unknown>[],
) {
  if (format === "csv") {
    const { default: Papa } = await import("papaparse");
    return parseCatalogCsvFiles({
      ingredients: new File(
        [Papa.unparse(ingredients, { columns: [...INGREDIENT_COLUMNS] })],
        "ingredients.csv",
      ),
      inventory: new File(
        [Papa.unparse(inventory, { columns: [...INVENTORY_COLUMNS] })],
        "inventory.csv",
      ),
    });
  }

  const XLSX = await import("xlsx");
  const workbook = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(
    workbook,
    XLSX.utils.json_to_sheet(ingredients, { header: [...INGREDIENT_COLUMNS] }),
    "Ingredients",
  );
  XLSX.utils.book_append_sheet(
    workbook,
    XLSX.utils.json_to_sheet(inventory, { header: [...INVENTORY_COLUMNS] }),
    "Inventory",
  );

  const buffer = XLSX.write(workbook, { bookType: format, type: "array" });
  return parseCatalogWorkbook(
    new File([new Uint8Array(buffer)], `catalog.${format}`),
  );
}

describe("buildCatalogImports round trip (export → import)", () => {
  it.each(["csv", "xlsx", "ods"] as const)(
    "imports an export back into an empty catalog as %s",
    async (format) => {
      const rows = await parseExport(format, ingredientRows, inventoryRows);

      const result = buildCatalogImports(rows, emptyCatalogContext());

      // The ingredients come back as new rows in file order...
      expect(result.pendingIngredients).toEqual([
        { name: "Rice", stock: 1000, unitId: gram.id },
        { name: "Vinegar", stock: 500, unitId: milliliter.id },
      ]);
      // ...and their presentations point at them by NAME: the `ingredientId`
      // of the export belongs to a database that no longer exists.
      expect(result.pendingPresentations).toEqual([
        {
          target: { kind: "new", name: "rice" },
          price: 7.5,
          packageQuantity: 5,
          unitId: kilogram.id,
        },
        {
          target: { kind: "new", name: "vinegar" },
          price: 1.2,
          packageQuantity: 1,
          unitId: milliliter.id,
        },
      ]);
      expect(result.skippedIngredients).toBe(0);
      expect(result.skippedPresentations).toBe(0);
    },
  );

  it("resolves a stale ingredientId through the ingredients table of the file", async () => {
    // Hand-made files (and exports whose name column was dropped) carry only
    // the id: it maps back to the name of the same file, then to the row
    // this import creates.
    const rows = await parseExport(
      "csv",
      ingredientRows,
      inventoryRows.map(({ ingredientName: _name, ...row }) => row),
    );

    const result = buildCatalogImports(rows, emptyCatalogContext());

    expect(result.pendingPresentations.map((item) => item.target)).toEqual([
      { kind: "new", name: "rice" },
      { kind: "new", name: "vinegar" },
    ]);
  });

  it("keeps resolving an inventory row that points at an existing ingredient", async () => {
    const rows = await parseExport("csv", ingredientRows, [
      { ...inventoryRows[0], ingredientId: 1, ingredientName: "" },
    ]);

    const result = buildCatalogImports(rows, {
      ...emptyCatalogContext(),
      currentIngredients: [
        {
          id: 1,
          name: "Rice",
          stock: 0,
          unitId: gram.id,
          unit: gram,
          pricePerUnit: 0.002,
          presentationCount: 1,
        },
      ],
    });

    expect(result.pendingIngredients).toEqual([
      { name: "Vinegar", stock: 500, unitId: milliliter.id },
    ]);
    expect(result.pendingPresentations[0].target).toEqual({
      kind: "existing",
      id: 1,
    });
  });

  it("falls back to the unit column when the unitId of the file is stale", async () => {
    // Units are seed data, but a file exported before a reseed carries ids
    // that no longer exist: the abbreviation next to it still resolves.
    const rows = await parseExport("csv", ingredientRows, [
      { ...inventoryRows[0], unitId: 999 },
    ]);

    const result = buildCatalogImports(rows, emptyCatalogContext());

    expect(result.pendingPresentations[0].unitId).toBe(kilogram.id);
  });

  it("reports an unknown ingredient with its row number", async () => {
    const rows = await parseExport("csv", ingredientRows, [
      { ...inventoryRows[0], ingredientId: 41, ingredientName: "" },
      { ...inventoryRows[1], ingredientId: 99, ingredientName: "" },
    ]);

    expect(() => buildCatalogImports(rows, emptyCatalogContext())).toThrow(
      /Row 2 \(Inventory sheet\): unknown ingredient "99"/,
    );
  });
});
