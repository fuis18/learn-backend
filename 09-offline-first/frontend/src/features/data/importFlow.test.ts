import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Unit } from "@/features/units";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import {
  assignByFileNames,
  assignSourceCategory,
  autoMatchTables,
  canAcceptImport,
  canImportDirectly,
  classifyFileFormat,
  executeImport,
  forceAssignCategory,
  getInvolvedCardIds,
  getMissingRequiredCategories,
  loadImportSources,
  mergeSources,
  validateFileNames,
  type ImportSource,
} from "./importFlow";
import { findCategoryByFile, findCategoryBySheet } from "./categories";
import * as ingredientsApi from "@/features/ingredients/api/ingredients.api";
import * as unitsApi from "@/features/units/api/units.api";
import * as suppliersApi from "@/features/suppliers/api/suppliers.api";
import * as inventoryApi from "@/features/inventory/api/inventory.api";
import * as recipesApi from "@/features/recipes/api/recipes.api";
import * as productsApi from "@/features/products/api/products.api";

vi.mock("@/features/ingredients/api/ingredients.api", () => ({
  listIngredients: vi.fn(),
  createIngredient: vi.fn(),
}));

vi.mock("@/features/units/api/units.api", () => ({
  listUnits: vi.fn(),
}));

vi.mock("@/features/suppliers/api/suppliers.api", () => ({
  listSuppliers: vi.fn(),
  createSupplier: vi.fn(),
}));

vi.mock("@/features/inventory/api/inventory.api", () => ({
  listInventory: vi.fn(),
}));

vi.mock("@/features/recipes/api/recipes.api", () => ({
  listRecipes: vi.fn(),
  createRecipe: vi.fn(),
}));

vi.mock("@/features/products/api/products.api", () => ({
  createProduct: vi.fn(),
}));

const gram: Unit = {
  id: 2,
  name: "Gram",
  abbreviation: "g",
  baseMultiplier: 1,
  unitType: "MASS",
  isPrimary: true,
};

const milliliter: Unit = {
  id: 6,
  name: "Milliliter",
  abbreviation: "ml",
  baseMultiplier: 1,
  unitType: "VOLUME",
  isPrimary: true,
};

const units = [gram, milliliter];

const rice: Ingredient = {
  id: 1,
  name: "Rice",
  stock: 10000,
  unitId: gram.id,
  unit: gram,
  unitCost: 0.002,
};

const csvTable = (fileName: string, rows: Record<string, string>[] = []) => ({
  fileName,
  format: "csv" as const,
  rows,
});

const sheetTable = (
  fileName: string,
  sheetName: string,
  rows: Record<string, string>[] = [],
) => ({
  fileName,
  format: "excel" as const,
  sheetName,
  rows,
});

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(unitsApi.listUnits).mockResolvedValue(units);
  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue([rice]);
  vi.mocked(ingredientsApi.createIngredient).mockImplementation(async (values) => ({
    imported: Array.isArray(values) ? values.length : 1,
    skipped: 0,
  }));
  vi.mocked(suppliersApi.listSuppliers).mockResolvedValue([]);
  vi.mocked(suppliersApi.createSupplier).mockImplementation(async (values) => ({
    imported: Array.isArray(values) ? values.length : 1,
    skipped: 0,
  }));
  vi.mocked(inventoryApi.listInventory).mockResolvedValue([]);
  vi.mocked(recipesApi.listRecipes).mockResolvedValue([]);
  vi.mocked(recipesApi.createRecipe).mockImplementation(async (values) => ({
    imported: Array.isArray(values) ? values.length : 1,
    skipped: 0,
  }));
  vi.mocked(productsApi.createProduct).mockResolvedValue({
    imported: 0,
    updated: 0,
    skipped: 0,
  });
});

describe("categories matching", () => {
  it("matches files and sheets by name, case and space insensitive", () => {
    expect(findCategoryByFile("ingredients.csv")?.id).toBe(
      "ingredients:ingredients",
    );
    expect(findCategoryByFile("recipe_steps.csv")?.id).toBe("recipes:steps");
    expect(findCategoryByFile("recipe_ingredients.csv")?.id).toBe(
      "recipes:ingredients",
    );
    expect(findCategoryByFile("products_items.csv")?.id).toBe(
      "products:items",
    );
    expect(findCategoryByFile("notes.csv")).toBeUndefined();

    expect(findCategoryBySheet("Recipe Steps")?.id).toBe("recipes:steps");
    expect(findCategoryBySheet("Product Items")?.id).toBe("products:items");
    expect(findCategoryBySheet("Recipe Ingredients")?.id).toBe(
      "recipes:ingredients",
    );

    // Older combined exports renamed a colliding sheet to
    // `${cardId} ${sheetName}`: the card prefix is stripped and the rest is
    // matched inside that same card, so those files import as-is.
    expect(findCategoryBySheet("recipes Ingredients")?.id).toBe(
      "recipes:ingredients",
    );
    expect(findCategoryBySheet("products ProductItems")?.id).toBe(
      "products:items",
    );
    expect(findCategoryBySheet("recipes Notes")).toBeUndefined();
  });
});

describe("validateFileNames", () => {
  it("accepts a valid single-format selection", () => {
    expect(validateFileNames([{ name: "ingredients.csv" }])).toBeNull();
    expect(
      validateFileNames([
        { name: "recipes.xlsx" },
        { name: "more.xls" },
      ]),
    ).toBeNull();
    expect(
      validateFileNames([
        { name: "recipes.ods" },
        { name: "more.xlsx" },
      ]),
    ).toBeNull();
  });

  it("rejects unsupported formats", () => {
    expect(validateFileNames([{ name: "ingredients.txt" }])).toBe(
      "Unsupported format. Use .csv, .xlsx, .xls or .ods",
    );
  });

  it("rejects mixing Excel/ODS and CSV in one selection", () => {
    expect(
      validateFileNames([
        { name: "ingredients.csv" },
        { name: "recipes.xlsx" },
      ]),
    ).toBe(
      "Do not mix Excel, ODS and CSV files in the same selection.",
    );
  });

  it("classifies .ods files as workbook imports", () => {
    expect(classifyFileFormat("catalog.ods")).toBe("excel");
    expect(classifyFileFormat("catalog.txt")).toBeNull();
  });

  it("rejects an empty selection", () => {
    expect(validateFileNames([])).toBe("Select at least one file.");
  });
});

describe("autoMatchTables", () => {
  it("matches CSV files and Excel sheets to their categories", () => {
    const sources = autoMatchTables([
      csvTable("ingredients.csv"),
      csvTable("recipe_steps.csv"),
      csvTable("recipe_ingredients.csv"),
      csvTable("notes.csv"),
      sheetTable("products.xlsx", "Products"),
      sheetTable("products.xlsx", "ProductItems"),
    ]);

    expect(sources.map((source) => source.categoryId)).toEqual([
      "ingredients:ingredients",
      "recipes:steps",
      "recipes:ingredients",
      null,
      "products:products",
      "products:items",
    ]);
    expect(sources[4].label).toBe("products.xlsx › Products");
    expect(sources[3].autoMatched).toBe(false);
  });

  it("falls back to the file name for a single-sheet workbook", () => {
    const [source] = autoMatchTables([
      sheetTable("ingredients.xlsx", "Sheet1"),
    ]);
    expect(source.categoryId).toBe("ingredients:ingredients");
  });

  it("maps the Ingredients sheet of a recipe workbook to the recipe card", () => {
    const sources = autoMatchTables([
      sheetTable("recipes.xlsx", "Recipes"),
      sheetTable("recipes.xlsx", "Steps"),
      sheetTable("recipes.xlsx", "Ingredients"),
    ]);

    expect(sources.map((source) => source.categoryId)).toEqual([
      "recipes:recipes",
      "recipes:steps",
      "recipes:ingredients",
    ]);
    expect(canImportDirectly(sources)).toBe(true);
  });

  it("keeps only one source per category", () => {
    const sources = autoMatchTables([
      csvTable("ingredients.csv"),
      csvTable("ingredient.csv"),
    ]);
    expect(sources[0].categoryId).toBe("ingredients:ingredients");
    expect(sources[1].categoryId).toBeNull();
  });

  it("maps every sheet of an older combined export to its own category", () => {
    // The exact shape of a data.ods exported before the collision fix: the
    // recipe workbook's Ingredients sheet was renamed to `${cardId} …` and
    // the catalog kept the plain name. Both must keep their own category —
    // the recipe sheet used to steal the catalog's, or go unmatched.
    const sources = autoMatchTables([
      sheetTable("data.ods", "Ingredients"),
      sheetTable("data.ods", "Suppliers"),
      sheetTable("data.ods", "Inventory"),
      sheetTable("data.ods", "Recipes"),
      sheetTable("data.ods", "Steps"),
      sheetTable("data.ods", "recipes Ingredients"),
      sheetTable("data.ods", "Products"),
      sheetTable("data.ods", "ProductItems"),
    ]);

    expect(sources.map((source) => source.categoryId)).toEqual([
      "ingredients:ingredients",
      "suppliers:suppliers",
      "inventory:inventory",
      "recipes:recipes",
      "recipes:steps",
      "recipes:ingredients",
      "products:products",
      "products:items",
    ]);
    expect(canImportDirectly(sources)).toBe(true);
  });
});

describe("assignment and completeness", () => {
  it("assigns a source manually and frees the category from the old one", () => {
    const sources = autoMatchTables([
      csvTable("ingredients.csv"),
      csvTable("suppliers.csv"),
    ]);

    const moved = assignSourceCategory(
      sources,
      "ingredients.csv",
      "suppliers:suppliers",
    );

    expect(
      moved.find((source) => source.id === "ingredients.csv")?.categoryId,
    ).toBe("suppliers:suppliers");
    expect(
      moved.find((source) => source.id === "suppliers.csv")?.categoryId,
    ).toBeNull();
  });

  it("requires the three recipe categories before accepting", () => {
    const partial = autoMatchTables([csvTable("recipes.csv")]);
    expect(getInvolvedCardIds(partial)).toEqual(["recipes"]);
    expect(
      getMissingRequiredCategories(partial).map((entry) => entry.category.id),
    ).toEqual(["recipes:steps", "recipes:ingredients"]);
    expect(canAcceptImport(partial)).toBe(false);
    expect(canImportDirectly(partial)).toBe(false);

    const full = autoMatchTables([
      csvTable("recipes.csv"),
      csvTable("recipe_steps.csv"),
      csvTable("recipe_ingredients.csv"),
    ]);
    expect(canAcceptImport(full)).toBe(true);
    expect(canImportDirectly(full)).toBe(true);
  });

  it("cannot accept when no source is assigned", () => {
    const sources = autoMatchTables([csvTable("notes.csv")]);
    expect(canAcceptImport(sources)).toBe(false);
    expect(canImportDirectly(sources)).toBe(false);
  });

  it("unlocks acceptance after assigning an unmatched source", () => {
    const sources = autoMatchTables([csvTable("notes.csv")]);
    const assigned = assignSourceCategory(
      sources,
      "notes.csv",
      "ingredients:ingredients",
    );
    expect(canAcceptImport(assigned)).toBe(true);
  });

  it("merges new sources replacing the same id and freeing duplicates", () => {
    const existing = autoMatchTables([csvTable("ingredients.csv")]);
    const incoming = autoMatchTables([
      csvTable("ingredients.csv", [{ name: "Milk" }]),
    ]);
    const merged = mergeSources(existing, incoming);

    expect(merged).toHaveLength(1);
    expect(merged[0].rows).toEqual([{ name: "Milk" }]);

    const duplicateCategory = mergeSources(
      autoMatchTables([csvTable("ingredients.csv")]),
      autoMatchTables([csvTable("ingredient.csv")]),
    );
    expect(
      duplicateCategory.find((source) => source.id === "ingredients.csv")
        ?.categoryId,
    ).toBeNull();
    expect(
      duplicateCategory.find((source) => source.id === "ingredient.csv")
        ?.categoryId,
    ).toBe("ingredients:ingredients");
  });
});

describe("forceAssignCategory", () => {
  it("claims an unmatched source for the card's only category", () => {
    const sources = autoMatchTables([csvTable("notes.csv")]);
    const assigned = forceAssignCategory(sources, "ingredients:ingredients");

    expect(assigned[0].categoryId).toBe("ingredients:ingredients");
    expect(assigned[0].autoMatched).toBe(false);
    expect(canImportDirectly(assigned)).toBe(true);
  });

  it("keeps the source that already matched and ignores the rest", () => {
    const sources = autoMatchTables([
      csvTable("notes.csv"),
      csvTable("ingredients.csv"),
    ]);

    const assigned = forceAssignCategory(sources, "ingredients:ingredients");

    expect(assigned.map((source) => source.categoryId)).toEqual([
      null,
      "ingredients:ingredients",
    ]);
    expect(assigned[1].autoMatched).toBe(true);
    expect(assigned[0].autoMatched).toBe(false);
  });

  it("gives the category to the first source when nothing matched", () => {
    const sources = autoMatchTables([
      csvTable("notes.csv"),
      csvTable("misc.csv"),
    ]);

    const assigned = forceAssignCategory(sources, "ingredients:ingredients");

    expect(assigned.map((source) => source.categoryId)).toEqual([
      "ingredients:ingredients",
      null,
    ]);
  });

  it("returns the sources untouched when there is nothing to assign", () => {
    expect(forceAssignCategory([], "ingredients:ingredients")).toEqual([]);
  });
});

describe("assignByFileNames", () => {
  it("assigns each source to the category of its input", () => {
    const sources = autoMatchTables([
      csvTable("recipes.csv"),
      csvTable("recipe_steps.csv"),
      csvTable("recipe_ingredients.csv"),
    ]);

    const assigned = assignByFileNames(sources, [
      { fileName: "recipes.csv", categoryId: "recipes:recipes" },
      { fileName: "recipe_steps.csv", categoryId: "recipes:steps" },
      { fileName: "recipe_ingredients.csv", categoryId: "recipes:ingredients" },
    ]);

    expect(assigned.map((source) => source.categoryId)).toEqual([
      "recipes:recipes",
      "recipes:steps",
      "recipes:ingredients",
    ]);
    expect(assigned.every((source) => !source.autoMatched)).toBe(true);
    expect(canImportDirectly(assigned)).toBe(true);
  });

  it("overrides a wrong name match with the chosen category", () => {
    const sources = autoMatchTables([csvTable("ingredients.csv")]);

    const assigned = assignByFileNames(sources, [
      { fileName: "ingredients.csv", categoryId: "suppliers:suppliers" },
    ]);

    expect(assigned[0].categoryId).toBe("suppliers:suppliers");
    expect(assigned[0].autoMatched).toBe(false);
  });

  it("leaves sources without a mapping unassigned", () => {
    const sources = autoMatchTables([csvTable("recipes.csv")]);
    const assigned = assignByFileNames(sources, []);

    expect(assigned[0].categoryId).toBeNull();
    expect(canImportDirectly(assigned)).toBe(false);
  });
});

describe("loadImportSources", () => {
  it("parses CSV files and auto-matches them by name", async () => {
    const file = new File(
      [["name,stock,unit_type", "Milk,100,VOLUME"].join("\n")],
      "ingredients.csv",
      { type: "text/csv" },
    );

    const { sources, error } = await loadImportSources([file]);

    expect(error).toBeNull();
    expect(sources).toHaveLength(1);
    expect(sources[0].categoryId).toBe("ingredients:ingredients");
    expect(sources[0].rows).toHaveLength(1);
  });

  it("reports a mixed selection without parsing", async () => {
    const { sources, error } = await loadImportSources([
      new File(["name\nRice"], "ingredients.csv", { type: "text/csv" }),
      new File(["name\nRice"], "recipes.xlsx"),
    ]);

    expect(sources).toEqual([]);
    expect(error).toBe(
      "Do not mix Excel, ODS and CSV files in the same selection.",
    );
  });

  it("parses an .ods workbook like an Excel one, sheet by sheet", async () => {
    // A minimal real ODS archive built with SheetJS: the parsing path is
    // exactly the one a LibreOffice export takes.
    const XLSX = await import("xlsx");
    const workbook = XLSX.utils.book_new();
    XLSX.utils.book_append_sheet(
      workbook,
      XLSX.utils.aoa_to_sheet([["name", "stock", "unit_type"], ["Milk", "100", "VOLUME"]]),
      "Ingredients",
    );
    const buffer = XLSX.write(workbook, { bookType: "ods", type: "array" });

    const file = new File([buffer], "ingredients.ods", {
      type: "application/vnd.oasis.opendocument.spreadsheet",
    });

    const { sources, error } = await loadImportSources([file]);

    expect(error).toBeNull();
    expect(sources).toHaveLength(1);
    expect(sources[0].categoryId).toBe("ingredients:ingredients");
    expect(sources[0].label).toBe("ingredients.ods › Ingredients");
    expect(sources[0].rows).toEqual([
      { name: "Milk", stock: "100", unit_type: "VOLUME" },
    ]);
  });
});

describe("executeImport", () => {
  it("imports ingredients and reports the card result", async () => {
    const sources = autoMatchTables([
      csvTable("ingredients.csv", [
        { name: "Milk", stock: "2000", unit_type: "VOLUME" },
        { name: "Rice", stock: "10", unit_type: "MASS" },
        { name: "Milk", stock: "1", unit_type: "VOLUME" },
      ]),
    ]);

    const report = await executeImport(sources);

    expect(ingredientsApi.createIngredient).toHaveBeenCalledWith([
      { name: "Milk", stock: 2000, unitId: milliliter.id },
    ]);
    expect(report).toEqual([
      {
        item: "Ingredients",
        category: "ingredients",
        ok: true,
        detail: "1 ingredient(s) imported, 2 skipped (duplicate names).",
      },
    ]);
  });

  it("runs each involved card and reports mixed results", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

    const sources = autoMatchTables([
      csvTable("suppliers.csv", [
        { name: "Bad supplier", contact_email: "not-an-email" },
      ]),
      csvTable("ingredients.csv", [
        { name: "Milk", stock: "2000", unit_type: "VOLUME" },
      ]),
    ]);

    const report = await executeImport(sources);

    expect(ingredientsApi.createIngredient).toHaveBeenCalledTimes(1);
    expect(suppliersApi.createSupplier).not.toHaveBeenCalled();

    // Ingredients run first (dependency order) and succeed; suppliers fail
    // with the row detail.
    expect(report).toHaveLength(2);
    expect(report[0]).toMatchObject({
      item: "Ingredients",
      category: "ingredients",
      ok: true,
    });
    expect(report[1]).toMatchObject({
      item: "Suppliers",
      category: "suppliers",
      ok: false,
    });
    expect(report[1].detail).toContain("Row 1 (suppliers.csv)");
    expect(report[1].detail).toContain("Contact email");
    errorSpy.mockRestore();
  });

  it("reports a failing card without stopping the others", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

    const sources = autoMatchTables([
      csvTable("inventory.csv", [
        {
          supplier: "Nobody",
          ingredient: "Rice",
          package_quantity: "5",
          unit: "g",
          price: "1",
        },
      ]),
    ]);

    const report = await executeImport(sources);

    expect(report).toEqual([
      {
        item: "Inventory",
        category: "inventory",
        ok: false,
        detail: 'Row 1 (inventory.csv): unknown supplier "Nobody" — import the suppliers first',
      },
    ]);
    errorSpy.mockRestore();
  });

  it("imports products with their items", async () => {
    vi.mocked(productsApi.createProduct).mockResolvedValue({
      imported: 1,
      updated: 0,
      skipped: 0,
    });

    const sources: ImportSource[] = autoMatchTables([
      csvTable("products.csv", [{ code: "100", name: "Water" }]),
      csvTable("products_items.csv", [
        {
          product_name: "Water",
          line_type: "ingredient",
          item: "Rice",
          quantity: "1",
        },
      ]),
    ]);

    const report = await executeImport(sources);

    expect(productsApi.createProduct).toHaveBeenCalledTimes(1);
    expect(report).toEqual([
      {
        item: "Products",
        category: "products",
        ok: true,
        detail: "1 imported, 0 updated, 0 omitted (no changes).",
      },
    ]);
  });
});
