import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Recipe } from "@/features/recipes/types/recipes.types";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import type { Unit } from "@/features/units";
import type { Product } from "../types/products.types";
import ProductImportDialog from "./ProductImportDialog";
import * as productsApi from "../api/products.api";
import * as recipesApi from "@/features/recipes/api/recipes.api";
import * as ingredientsApi from "@/features/ingredients/api/ingredients.api";

vi.mock("../api/products.api", () => ({
  listProducts: vi.fn(),
  getProduct: vi.fn(),
  getProductByCode: vi.fn(),
  getProductByName: vi.fn(),
  getProductByLike: vi.fn(),
  createProduct: vi.fn(),
  updateProduct: vi.fn(),
  deleteProduct: vi.fn(),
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
  updateIngredient: vi.fn(),
  deleteIngredient: vi.fn(),
}));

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

const createdProduct: Product = {
  id: 50,
  code: "100",
  name: "Ceviche combo",
  items: [],
  price: 9.9,
};

function csvFile(text: string, name: string): File {
  return new File([text], name, { type: "text/csv" });
}

async function renderOpenDialog(currentData: Product[] = []) {
  renderWithProviders(
    <ProductImportDialog
      currentData={currentData}
      trigger={<button type="button">Open import</button>}
    />,
  );
  await userEvent.click(await screen.findByText("Open import"));
  expect(await screen.findByText("Import products")).toBeInTheDocument();
  return screen.getByRole("button", { name: "Import" });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(recipesApi.listRecipes).mockResolvedValue([ceviche]);
  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue([rice]);
  vi.mocked(productsApi.createProduct).mockResolvedValue(createdProduct);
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
      screen.getByText("1 product(s) imported, 0 skipped (duplicates)."),
    ).toBeInTheDocument();

    expect(productsApi.createProduct).toHaveBeenCalledTimes(1);
    expect(productsApi.createProduct).toHaveBeenCalledWith({
      code: "100",
      name: "Ceviche combo",
      items: [
        {
          lineType: "recipe",
          recipeId: ceviche.id,
          ingredientId: 0,
          quantity: 2,
        },
        {
          lineType: "ingredient",
          recipeId: 0,
          ingredientId: rice.id,
          quantity: 5000,
        },
      ],
    });
  });

  it("shows the real reason a row is rejected without creating anything", async () => {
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
    expect(productsApi.createProduct).not.toHaveBeenCalled();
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
      await screen.findByText("Unsupported format. Use .xlsx or .xls"),
    ).toBeInTheDocument();
  });
});
