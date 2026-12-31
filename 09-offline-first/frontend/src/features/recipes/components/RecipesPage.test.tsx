import { StrictMode } from "react";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { QueryClient } from "@tanstack/react-query";
import { renderWithProviders } from "@/test/utils";
import type {
  Recipe,
  RecipeImportItem,
  RecipeImportResult,
  RecipeInput,
} from "../types/recipes.types";
import type { Ingredient } from "@/features/ingredients";
import type { Unit } from "@/features/units";
import RecipesPage from "./RecipesPage";
import * as recipesApi from "../api/recipes.api";
import * as ingredientsApi from "@/features/ingredients/api/ingredients.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/recipes.api", () => ({
  listRecipes: vi.fn(),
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

const milliliter: Unit = {
  id: 6,
  name: "Milliliter",
  abbreviation: "ml",
  baseMultiplier: 1,
  unitType: "VOLUME",
  isPrimary: true,
};

const tablespoon: Unit = {
  id: 15,
  name: "Tablespoon",
  abbreviation: "tbsp",
  baseMultiplier: 14.786765,
  unitType: "VOLUME",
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

const units = [gram, kilogram, milliliter, tablespoon, unit];

const ingredient = (
  id: number,
  name: string,
  definition: Unit,
): Ingredient => ({
  id,
  name,
  stock: 0,
  unitId: definition.id,
  unit: definition,
  unitCost: 0.002,
});

const inventoryCatalog = [
  ingredient(1, "All-purpose flour", gram),
  ingredient(2, "Milk", milliliter),
  ingredient(3, "Egg", unit),
  ingredient(4, "Maple syrup", milliliter),
  ingredient(5, "Chicken thighs", gram),
  ingredient(6, "Coconut milk", milliliter),
  ingredient(7, "Curry paste", tablespoon),
  ingredient(8, "Beef chuck", gram),
  ingredient(9, "Carrots", unit),
  ingredient(10, "Potatoes", unit),
  ingredient(11, "Beef stock", milliliter),
  ingredient(12, "Fresh thyme", unit),
  ingredient(13, "Garlic", unit),
  ingredient(14, "Ginger", gram),
  ingredient(15, "Curry powder", tablespoon),
  ingredient(16, "Chili", unit),
];

const baseRecipes: Recipe[] = [
  {
    id: 1,
    name: "Classic Pancakes",
    description: "Fluffy pancakes for a slow weekend breakfast.",
    servingSize: 4,
    level: "Easy",
    tags: ["breakfast", "sweet"],
    ingredients: [
      {
        id: 1001,
        name: "All-purpose flour",
        ingredientId: 1,
        quantity: 200,
        unitId: 2,
        unit: "g",
        unitType: "MASS",
        optional: false,
        lineTotal: 0.4,
      },
      {
        id: 1002,
        name: "Milk",
        ingredientId: 2,
        quantity: 250,
        unitId: 6,
        unit: "ml",
        unitType: "VOLUME",
        optional: false,
        lineTotal: 0.5,
      },
    ],
    steps: [
      {
        id: 2001,
        stepNumber: 1,
        type: "instruction",
        instruction:
          "Whisk the flour, milk and egg together until the batter is smooth.",
        durationMin: 5,
      },
    ],
    totalPrice: 0.9,
    pricePerServing: 0.225,
    totalDurationMin: 5,
  },
  {
    id: 2,
    name: "Chicken Curry",
    description: "A fragrant weeknight curry built on a homemade paste.",
    servingSize: 4,
    level: "Medium",
    tags: ["dinner", "spicy"],
    ingredients: [
      {
        id: 1101,
        name: "Chicken thighs",
        ingredientId: 5,
        quantity: 600,
        unitId: 2,
        unit: "g",
        unitType: "MASS",
        optional: false,
        lineTotal: 1.2,
      },
    ],
    steps: [
      {
        id: 2101,
        stepNumber: 1,
        type: "subrecipe",
        subRecipeId: 4,
        subRecipeName: "Curry Paste",
        durationMin: 5,
        notes: "Prepare the paste before starting the curry.",
      },
      {
        id: 2102,
        stepNumber: 2,
        type: "instruction",
        instruction:
          "Sear the chicken in a large pan until golden on all sides.",
        durationMin: 8,
      },
    ],
    totalPrice: 1.2,
    pricePerServing: 0.3,
    totalDurationMin: 13,
  },
  {
    id: 3,
    name: "Beef Stew",
    description: "A comforting stew that gets better as it simmers.",
    servingSize: 6,
    level: "Hard",
    tags: ["dinner", "comfort"],
    ingredients: [],
    steps: [
      {
        id: 2201,
        stepNumber: 1,
        type: "instruction",
        instruction:
          "Brown the beef in batches in a heavy pot, then set it aside.",
        durationMin: 15,
      },
    ],
    totalPrice: 4,
    pricePerServing: 0.67,
    totalDurationMin: 15,
  },
  {
    id: 4,
    name: "Curry Paste",
    description: "A quick aromatic paste for the curry base.",
    servingSize: 4,
    level: "Easy",
    tags: ["component", "spicy"],
    ingredients: [],
    steps: [
      {
        id: 3201,
        stepNumber: 1,
        type: "instruction",
        instruction:
          "Blend the garlic, ginger, curry powder and chili into a paste.",
        durationMin: 5,
      },
    ],
    totalPrice: 1.5,
    pricePerServing: 0.38,
    totalDurationMin: 5,
  },
];

const toRecipe = (id: number, input: RecipeInput): Recipe => ({
  id,
  ...input,
  ingredients: input.ingredients.map((line, index) => {
    const definition = inventoryCatalog.find(
      (item) => item.id === line.ingredientId,
    );
    return {
      id: 9000 + index,
      name: definition?.name ?? "",
      ingredientId: line.ingredientId,
      quantity: line.quantity,
      unitId: line.unitId,
      unit: definition?.unit.abbreviation ?? "",
      unitType: definition?.unit.unitType ?? "OTHER",
      notes: line.notes,
      optional: line.optional,
      lineTotal: 0,
    };
  }),
  steps: input.steps.map((step, index) => ({
    id: 8000 + index,
    stepNumber: index + 1,
    ...step,
    durationMin: step.durationMin ?? 0,
  })),
  totalPrice: 0,
  pricePerServing: 0,
  totalDurationMin: input.steps.reduce(
    (total, step) => total + (step.durationMin ?? 0),
    0,
  ),
});

let recipes: Recipe[];
// The real mutations invalidate ["recipes"] in the data layer; these api
// mocks replace that layer, so they refresh the query cache the same way.
let queryClient: QueryClient | null = null;

const renderPage = () => {
  const result = renderWithProviders(
    <StrictMode>
      <RecipesPage />
    </StrictMode>,
  );
  queryClient = result.queryClient;
  return result;
};

beforeEach(() => {
  vi.clearAllMocks();
  queryClient = null;
  recipes = structuredClone(baseRecipes);

  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue(
    structuredClone(inventoryCatalog),
  );
  // Mimic the backend: ?like= returns ingredients whose name contains the
  // query (case-insensitive), capped by the server; ?name= returns the
  // single exact (case-insensitive) match or undefined.
  vi.mocked(ingredientsApi.getIngredientByLike).mockImplementation(
    async (query: string) =>
      structuredClone(
        inventoryCatalog.filter((item) =>
          item.name.toLowerCase().includes(query.toLowerCase()),
        ),
      ),
  );
  vi.mocked(ingredientsApi.getIngredientByName).mockImplementation(
    async (name: string) =>
      structuredClone(
        inventoryCatalog.filter(
          (item) => item.name.toLowerCase() === name.toLowerCase(),
        ),
      )[0],
  );
  vi.mocked(unitsApi.listUnits).mockResolvedValue(structuredClone(units));
  vi.mocked(recipesApi.listRecipes).mockImplementation(async () =>
    structuredClone(recipes),
  );
  vi.mocked(recipesApi.createRecipe).mockImplementation(
    (async (input: RecipeInput | RecipeImportItem[]) => {
      if (Array.isArray(input)) {
        return { imported: input.length, skipped: 0 };
      }
      const recipe = toRecipe(recipes.length + 1, input);
      recipes = [...recipes, recipe];
      await queryClient?.invalidateQueries({ queryKey: ["recipes"] });
      return structuredClone(recipe);
    }) as unknown as (
      values: RecipeImportItem[],
    ) => Promise<RecipeImportResult>,
  );
  vi.mocked(recipesApi.updateRecipe).mockImplementation(async (id, input) => {
    const recipe = toRecipe(id, input);
    recipes = recipes.map((item) => (item.id === id ? recipe : item));
    await queryClient?.invalidateQueries({ queryKey: ["recipes"] });
    return structuredClone(recipe);
  });
  vi.mocked(recipesApi.deleteRecipe).mockImplementation(async (id) => {
    recipes = recipes.filter((recipe) => recipe.id !== id);
    await queryClient?.invalidateQueries({ queryKey: ["recipes"] });
  });
});

describe("RecipesPage", () => {
  it("creates a recipe with an ingredient and a step", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(await screen.findByRole("button", { name: "New recipe" }));

    await browser.type(screen.getByLabelText("Name"), "Test recipe");
    await browser.type(
      screen.getByLabelText("Description"),
      "A recipe created by the integration test.",
    );

    await browser.click(
      screen.getByRole("button", { name: "Add ingredient" }),
    );
    await browser.type(
      screen.getByLabelText("Ingredient 1 ingredient"),
      "flour",
    );
    await browser.click(
      await screen.findByRole("option", { name: /All-purpose flour/ }),
    );
    await browser.type(
      screen.getByLabelText("Ingredient 1 quantity"),
      "50",
    );

    await browser.click(screen.getByRole("button", { name: "Add step" }));
    await browser.type(
      screen.getByLabelText("Step 1 instruction"),
      "Mix everything together.",
    );

    await browser.click(
      screen.getByRole("button", { name: "Create recipe" }),
    );

    await waitFor(() => expect(recipesApi.createRecipe).toHaveBeenCalled());
    expect(
      await screen.findByRole("cell", { name: /Test recipe/ }),
    ).toBeInTheDocument();
  });

  it("loads a recipe that links another recipe as a step", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(
      await screen.findByRole("cell", { name: /Chicken Curry/ }),
    );

    expect(screen.getByLabelText("Step 1 subrecipe")).toHaveTextContent(
      "Curry Paste",
    );
    expect(
      screen.getByRole("cell", { name: /Curry Paste/ }),
    ).toBeInTheDocument();
  });

  it("updates the selected recipe and refreshes the table", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByRole("cell", { name: /Classic Pancakes/ });
    const nameInput = screen.getByLabelText("Name");
    await browser.clear(nameInput);
    await browser.type(nameInput, "Updated pancakes");

    await browser.click(
      screen.getByRole("button", { name: "Save changes" }),
    );

    await waitFor(() => expect(recipesApi.updateRecipe).toHaveBeenCalled());
    expect(
      await screen.findByRole("cell", { name: /Updated pancakes/ }),
    ).toBeInTheDocument();
  });

  it("deletes the selected recipe from the table", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByRole("cell", { name: /Classic Pancakes/ });
    await browser.click(screen.getAllByRole("button", { name: "Delete" })[0]);

    const dialog = screen.getByRole("dialog");
    await browser.click(
      within(dialog).getByRole("button", { name: "Delete" }),
    );

    await waitFor(() => expect(recipesApi.deleteRecipe).toHaveBeenCalled());
    await waitFor(() =>
      expect(
        screen.queryByRole("cell", { name: /Classic Pancakes/ }),
      ).not.toBeInTheDocument(),
    );
  });

  it("handles deleting every recipe", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByRole("cell", { name: /Classic Pancakes/ });

    for (let index = 0; index < 4; index++) {
      await browser.click(
        screen.getAllByRole("button", { name: "Delete" })[0],
      );
      const dialog = screen.getByRole("dialog");
      await browser.click(
        within(dialog).getByRole("button", { name: "Delete" }),
      );
      await waitFor(() =>
        expect(recipesApi.deleteRecipe).toHaveBeenCalledTimes(index + 1),
      );
    }

    expect(await screen.findByText("No recipes yet.")).toBeInTheDocument();
  });

  it("changes the difficulty with the select component", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByRole("cell", { name: /Classic Pancakes/ });
    await browser.click(screen.getByLabelText("Difficulty"));
    await browser.click(await screen.findByRole("option", { name: "Hard" }));

    await browser.click(
      screen.getByRole("button", { name: "Save changes" }),
    );

    await waitFor(() => expect(recipesApi.updateRecipe).toHaveBeenCalled());
    const row = await screen.findByRole("row", {
      name: /Classic Pancakes/,
    });

    expect(within(row).getByText("Hard")).toBeInTheDocument();
  });

  it("switches a step type with the select component", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(
      await screen.findByRole("cell", { name: /Chicken Curry/ }),
    );

    await browser.click(screen.getByLabelText("Step 1 type"));
    await browser.click(
      await screen.findByRole("option", { name: "Instruction" }),
    );

    expect(screen.getByLabelText("Step 1 instruction")).toBeInTheDocument();
    expect(
      screen.queryByLabelText("Step 1 subrecipe"),
    ).not.toBeInTheDocument();
  });

  it("clears a step reference when its subrecipe is deleted", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(
      await screen.findByRole("cell", { name: /Chicken Curry/ }),
    );

    const subRecipeRow = screen.getByRole("row", { name: /Curry Paste/ });
    await browser.click(
      within(subRecipeRow).getByRole("button", { name: "Delete" }),
    );

    const dialog = screen.getByRole("dialog");
    await browser.click(
      within(dialog).getByRole("button", { name: "Delete" }),
    );

    await waitFor(() =>
      expect(screen.getByLabelText("Step 1 subrecipe")).toHaveTextContent(
        "Select a subrecipe",
      ),
    );
  });
});
