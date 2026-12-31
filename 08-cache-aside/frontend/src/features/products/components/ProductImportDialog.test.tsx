import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Recipe } from "@/features/recipes/types/recipes.types";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import type { Unit } from "@/features/units";
import ProductImportDialog from "./ProductImportDialog";
import * as productsApi from "../api/products.api";
import * as recipesApi from "@/features/recipes/api/recipes.api";
import * as ingredientsApi from "@/features/ingredients/api/ingredients.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/products.api", () => ({
  listProducts: vi.fn(),
  getProduct: vi.fn(),
  getProductByCode: vi.fn(),
  getProductByName: vi.fn(),
  getProductByLike: vi.fn(),
  createProduct: vi.fn(),
  updateProduct: vi.fn(),
  deleteProduct: vi.fn(),
  importProducts: vi.fn(),
}));

vi.mock("@/features/recipes/api/recipes.api", () => ({
  listRecipes: vi.fn(),
  getRecipe: vi.fn(),
  getRecipeByLike: vi.fn(),
  createRecipe: vi.fn(),
  updateRecipe: vi.fn(),
  deleteRecipe: vi.fn(),
}));

vi.mock("@/features/ingredients/api/ingredients.api", () => ({
  listIngredients: vi.fn(),
  getIngredient: vi.fn(),
  getIngredientByName: vi.fn(),
  getIngredientByLike: vi.fn(),
  createIngredient: vi.fn(),
  importIngredients: vi.fn(),
  updateIngredient: vi.fn(),
  deleteIngredient: vi.fn(),
}));

vi.mock("@/features/units/api/units.api", () => ({
  listUnits: vi.fn(),
}));

const gram: Unit = {
  id: 2,
  name: "Gram",
  abbreviation: "g",
  baseMultiplier: 1,
  unitType: "MASS",
  isPrimary: true,
};

// The primary unit of type UNITS: every recipe line binds to it.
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
  tags: [],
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

function csvFile(text: string, name: string): File {
  return new File([text], name, { type: "text/csv" });
}

async function renderOpenDialog() {
  renderWithProviders(<ProductImportDialog trigger={<button type="button">Open import</button>} />);
  await userEvent.click(await screen.findByText("Open import"));
  expect(await screen.findByText("Import products")).toBeInTheDocument();
  return screen.getByRole("button", { name: "Import" });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(recipesApi.listRecipes).mockResolvedValue([ceviche]);
  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue([rice]);
  vi.mocked(unitsApi.listUnits).mockResolvedValue([gram, portion]);
  vi.mocked(productsApi.importProducts).mockResolvedValue({
    imported: 1,
    updated: 0,
    skipped: 0,
  });
});

describe("ProductImportDialog", () => {
  it("enables the import only when both csv files are selected", async () => {
    const importButton = await renderOpenDialog();

    await userEvent.click(screen.getByRole("radio", { name: /Two files/ }));
    expect(importButton).toBeDisabled();

    fireEvent.change(screen.getByLabelText("Products file"), {
      target: { files: [csvFile("code,name", "products.csv")] },
    });
    expect(importButton).toBeDisabled();

    fireEvent.change(screen.getByLabelText("Items file"), {
      target: { files: [csvFile("product_name,item", "products_items.csv")] },
    });
    expect(importButton).toBeEnabled();
  });

  it("imports both csv files resolving recipe and ingredient references", async () => {
    const importButton = await renderOpenDialog();
    await userEvent.click(screen.getByRole("radio", { name: /Two files/ }));

    fireEvent.change(screen.getByLabelText("Products file"), {
      target: {
        files: [
          csvFile(
            ["id,code,name,price", "1,100,Ceviche combo,9.90"].join("\n"),
            "products.csv",
          ),
        ],
      },
    });
    fireEvent.change(screen.getByLabelText("Items file"), {
      target: {
        files: [
          csvFile(
            [
              "product_code,product_name,line_type,item,quantity,unit_price,line_total",
              "100,Ceviche combo,recipe,Classic Ceviche,2,4.95,9.90",
              "100,Ceviche combo,ingredient,Rice,5000,0.0015,7.50",
            ].join("\n"),
            "products_items.csv",
          ),
        ],
      },
    });

    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(
      screen.getByText("1 imported, 0 updated, 0 omitted (no changes)."),
    ).toBeInTheDocument();

    // The whole file travels in ONE request; the server answers with the
    // counts. Every line carries its unitId: the recipe line the primary
    // unit of type UNITS, the ingredient line the ingredient's own unit.
    expect(productsApi.importProducts).toHaveBeenCalledTimes(1);
    expect(productsApi.importProducts).toHaveBeenCalledWith([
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
          {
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

  it("shows the real reason a row is rejected without importing anything", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const importButton = await renderOpenDialog();
    await userEvent.click(screen.getByRole("radio", { name: /Two files/ }));

    fireEvent.change(screen.getByLabelText("Products file"), {
      target: {
        files: [csvFile(["code,name", "100,Ceviche combo"].join("\n"), "products.csv")],
      },
    });
    fireEvent.change(screen.getByLabelText("Items file"), {
      target: {
        files: [
          csvFile(
            [
              "product_name,line_type,item,quantity",
              "Ceviche combo,recipe,Ghost,1",
            ].join("\n"),
            "products_items.csv",
          ),
        ],
      },
    });

    await userEvent.click(importButton);

    expect(
      await screen.findByText('Row 1 (products_items.csv): unknown recipe "Ghost"'),
    ).toBeInTheDocument();

    expect(screen.getByText("Import products")).toBeInTheDocument();
    expect(productsApi.importProducts).not.toHaveBeenCalled();
    errorSpy.mockRestore();
  });

  it("rejects unsupported files in excel mode", async () => {
    await renderOpenDialog();

    const input = document.querySelector<HTMLInputElement>(
      "#product-file-input",
    );
    expect(input).not.toBeNull();
    fireEvent.change(input!, {
      target: { files: [csvFile("code,name", "products.csv")] },
    });

    expect(
      await screen.findByText("Unsupported format. Use .xlsx, .xls or .ods"),
    ).toBeInTheDocument();
  });

  it("accepts an .ods workbook in excel mode", async () => {
    await renderOpenDialog();

    const input = document.querySelector<HTMLInputElement>(
      "#product-file-input",
    );
    expect(input).not.toBeNull();
    fireEvent.change(input!, {
      target: {
        files: [
          new File(["ods"], "products.ods", {
            type: "application/vnd.oasis.opendocument.spreadsheet",
          }),
        ],
      },
    });

    expect(
      await screen.findByText("Selected file: products.ods"),
    ).toBeInTheDocument();
  });
});
