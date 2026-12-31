import { beforeEach, describe, expect, it, vi } from "vitest";
import { saveFileAs } from "@/lib/saveFile";
import type { Unit } from "@/features/units";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import type { Recipe } from "@/features/recipes/types/recipes.types";
import {
  exportSelectedCsv,
  exportSelectedExcel,
  exportSelectedOds,
} from "./exportCombined";
import * as ingredientsApi from "@/features/ingredients/api/ingredients.api";
import * as recipesApi from "@/features/recipes/api/recipes.api";

vi.mock("@/lib/saveFile", () => ({
  saveFileAs: vi.fn((options: { defaultName: string }) =>
    Promise.resolve(options.defaultName),
  ),
}));

vi.mock("@/features/ingredients/api/ingredients.api", () => ({
  listIngredients: vi.fn(),
}));

vi.mock("@/features/recipes/api/recipes.api", () => ({
  listRecipes: vi.fn(),
}));

const gram: Unit = {
  id: 2,
  name: "Gram",
  abbreviation: "g",
  baseMultiplier: 1,
  unitType: "MASS",
  isPrimary: true,
};

const rice: Ingredient = {
  id: 1,
  name: "Rice",
  stock: 1000,
  unitId: gram.id,
  unit: gram,
  unitCost: 0.002,
};

const recipe: Recipe = {
  id: 7,
  name: "Base",
  description: "A base recipe",
  servingSize: 2,
  level: "Easy",
  tags: [],
  ingredients: [],
  steps: [],
  totalPrice: 1,
  pricePerServing: 0.5,
  totalDurationMin: 0,
};

const savedFiles = () =>
  vi.mocked(saveFileAs).mock.calls.map(([options]) => options);

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue([rice]);
  vi.mocked(recipesApi.listRecipes).mockResolvedValue([recipe]);
});

describe("exportCombined", () => {
  it("writes one CSV file per dataset of the selected cards", async () => {
    const name = await exportSelectedCsv(["recipes"]);

    expect(savedFiles().map((file) => file.defaultName)).toEqual([
      "recipes.csv",
      "recipe_steps.csv",
      "recipe_ingredients.csv",
    ]);
    expect(name).toBe(
      "recipes.csv + recipe_steps.csv + recipe_ingredients.csv",
    );
  });

  it("writes one workbook with a unique sheet per dataset", async () => {
    const name = await exportSelectedExcel(["ingredients", "recipes"]);

    expect(name).toBe("data.xlsx");
    const files = savedFiles();
    expect(files).toHaveLength(1);
    expect(files[0].defaultName).toBe("data.xlsx");

    const XLSX = await import("xlsx");
    const book = XLSX.read(new Uint8Array(files[0].content), {
      type: "array",
    });
    expect(book.SheetNames).toHaveLength(4);
    expect(new Set(book.SheetNames).size).toBe(4);
    expect(book.SheetNames).toContain("Recipes");
    expect(book.SheetNames).toContain("Steps");
  });

  it("uses the card name for a single-card workbook", async () => {
    const name = await exportSelectedExcel(["recipes"]);
    expect(name).toBe("recipes.xlsx");
  });

  it("writes one OpenDocument spreadsheet with a unique sheet per dataset", async () => {
    const name = await exportSelectedOds(["ingredients", "recipes"]);

    expect(name).toBe("data.ods");
    const files = savedFiles();
    expect(files).toHaveLength(1);
    expect(files[0].defaultName).toBe("data.ods");

    // SheetJS writes a real ODS archive: it parses back with every sheet.
    const XLSX = await import("xlsx");
    const book = XLSX.read(new Uint8Array(files[0].content), {
      type: "array",
    });
    expect(book.SheetNames).toHaveLength(4);
    expect(new Set(book.SheetNames).size).toBe(4);
    expect(book.SheetNames).toContain("Recipes");
    expect(book.SheetNames).toContain("Steps");
  });

  it("uses the card name for a single-card OpenDocument spreadsheet", async () => {
    const name = await exportSelectedOds(["recipes"]);
    expect(name).toBe("recipes.ods");
  });

  it("does nothing when no card is selected", async () => {
    expect(await exportSelectedExcel([])).toBeNull();
    expect(await exportSelectedOds([])).toBeNull();
    expect(await exportSelectedCsv([])).toBeNull();
    expect(saveFileAs).not.toHaveBeenCalled();
  });
});
