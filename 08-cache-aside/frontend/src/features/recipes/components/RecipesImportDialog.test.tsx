import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Recipe } from "../types/recipes.types";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import type { Unit } from "@/features/units";
import RecipesImportDialog from "./RecipesImportDialog";
import * as recipesApi from "../api/recipes.api";
import * as ingredientsApi from "@/features/ingredients/api/ingredients.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/recipes.api", () => ({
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

const kilogram: Unit = {
  id: 3,
  name: "Kilogram",
  abbreviation: "kg",
  baseMultiplier: 1000,
  unitType: "MASS",
  isPrimary: false,
};

const unit: Unit = {
  id: 19,
  name: "Unit",
  abbreviation: "unit",
  baseMultiplier: 1,
  unitType: "UNITS",
  isPrimary: true,
};

const rice: Ingredient = {
  id: 1,
  name: "Rice",
  stock: 1000,
  unitId: gram.id,
  unit: gram,
  pricePerUnit: 0.002,
  presentationCount: 1,
};

const baseRecipe: Recipe = {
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

const tartRecipe: Recipe = {
  id: 42,
  name: "Tart",
  description: "A tart",
  servingSize: 4,
  level: "Easy",
  tags: ["dessert"],
  ingredients: [],
  steps: [],
  totalPrice: 4,
  pricePerServing: 1,
  totalDurationMin: 0,
};

function csvFile(text: string, name: string): File {
  return new File([text], name, { type: "text/csv" });
}

function selectCsv(key: "Recipes file" | "Steps file" | "Ingredients file", file: File) {
  const input = screen.getByLabelText(key);
  fireEvent.change(input, { target: { files: [file] } });
}

async function renderOpenDialog() {
  renderWithProviders(
    <RecipesImportDialog trigger={<button type="button">Open import</button>} />,
  );
  await userEvent.click(await screen.findByText("Open import"));
  expect(await screen.findByText("Import recipes")).toBeInTheDocument();
  return screen.getByRole("button", { name: "Import" });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(recipesApi.listRecipes).mockResolvedValue([baseRecipe]);
  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue([rice]);
  vi.mocked(unitsApi.listUnits).mockResolvedValue([gram, kilogram, unit]);
  vi.mocked(recipesApi.createRecipe).mockResolvedValue(tartRecipe);
  vi.mocked(recipesApi.updateRecipe).mockResolvedValue(tartRecipe);
});

describe("RecipesImportDialog", () => {
  it("enables the import only when the three csv files are selected", async () => {
    const importButton = await renderOpenDialog();

    await userEvent.click(screen.getByRole("radio", { name: /Three files/ }));
    expect(importButton).toBeDisabled();

    selectCsv("Recipes file", csvFile("name,description", "recipes.csv"));
    expect(importButton).toBeDisabled();

    selectCsv("Steps file", csvFile("recipe,step_number", "recipe_steps.csv"));
    expect(importButton).toBeDisabled();

    selectCsv(
      "Ingredients file",
      csvFile("recipe,ingredient", "recipe_ingredients.csv"),
    );
    expect(importButton).toBeEnabled();
  });

  it("imports the three csv files, creating first and rewriting subrecipes after", async () => {
    const importButton = await renderOpenDialog();
    await userEvent.click(screen.getByRole("radio", { name: /Three files/ }));

    selectCsv(
      "Recipes file",
      csvFile(
        [
          "name,description,serving_size,level,tags",
          "Tart,A tart,4,Easy,dessert",
        ].join("\n"),
        "recipes.csv",
      ),
    );
    selectCsv(
      "Steps file",
      csvFile(
        [
          "recipe,step_number,type,instruction,sub_recipe,duration_min,notes",
          "Tart,1,subrecipe,,Base,5,",
          "Tart,2,instruction,Chill,,10,",
        ].join("\n"),
        "recipe_steps.csv",
      ),
    );
    selectCsv(
      "Ingredients file",
      csvFile(
        [
          "recipe,position,ingredient,quantity,unit,notes,optional",
          "Tart,1,Rice,500,g,rinsed,false",
        ].join("\n"),
        "recipe_ingredients.csv",
      ),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(
      screen.getByText("1 recipe(s) imported, 0 skipped (duplicates)."),
    ).toBeInTheDocument();

    // First phase: created without the subrecipe step (its id did not exist).
    expect(recipesApi.createRecipe).toHaveBeenCalledTimes(1);
    expect(recipesApi.createRecipe).toHaveBeenCalledWith({
      name: "Tart",
      description: "A tart",
      servingSize: 4,
      level: "Easy",
      tags: ["dessert"],
      ingredients: [
        {
          ingredientId: rice.id,
          quantity: 500,
          unitId: gram.id,
          notes: "rinsed",
          optional: false,
        },
      ],
      steps: [
        { type: "instruction", instruction: "Chill", durationMin: 10, notes: "" },
      ],
    });

    // Second phase: the subrecipe step is added once the ids are known.
    expect(recipesApi.updateRecipe).toHaveBeenCalledTimes(1);
    expect(recipesApi.updateRecipe).toHaveBeenCalledWith(
      tartRecipe.id,
      expect.objectContaining({
        steps: [
          { type: "subrecipe", subRecipeId: baseRecipe.id, durationMin: 5, notes: "" },
          { type: "instruction", instruction: "Chill", durationMin: 10, notes: "" },
        ],
      }),
    );
  });

  it("shows the real reason a row is rejected without creating anything", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const importButton = await renderOpenDialog();
    await userEvent.click(screen.getByRole("radio", { name: /Three files/ }));

    selectCsv(
      "Recipes file",
      csvFile(
        ["name,description,serving_size,level", "Tart,A tart,4,Easy"].join("\n"),
        "recipes.csv",
      ),
    );
    selectCsv(
      "Steps file",
      csvFile(
        [
          "recipe,step_number,type,instruction,duration_min",
          "Tart,1,instruction,Chill,10",
        ].join("\n"),
        "recipe_steps.csv",
      ),
    );
    selectCsv(
      "Ingredients file",
      csvFile(
        ["recipe,ingredient,quantity,unit", "Tart,Rice,500,unit"].join("\n"),
        "recipe_ingredients.csv",
      ),
    );

    await userEvent.click(importButton);

    expect(
      await screen.findByText(/is not compatible with ingredient/),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Row 1 \(recipe_ingredients\.csv\)/),
    ).toBeInTheDocument();

    // Nothing was created: the dialog stays open so the file can be fixed.
    expect(screen.getByText("Import recipes")).toBeInTheDocument();
    expect(recipesApi.createRecipe).not.toHaveBeenCalled();
    errorSpy.mockRestore();
  });

  it("rejects unsupported files in excel mode", async () => {
    await renderOpenDialog();

    fireEvent.change(screen.getByLabelText(/Drag an Excel file here/), {
      target: { files: [csvFile("name", "recipes.csv")] },
    });

    expect(
      await screen.findByText("Unsupported format. Use .xlsx or .xls"),
    ).toBeInTheDocument();
  });
});
