import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Unit } from "@/features/units";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import DataPage from "./DataPage";
import * as ingredientsApi from "@/features/ingredients/api/ingredients.api";
import * as unitsApi from "@/features/units/api/units.api";
import * as suppliersApi from "@/features/suppliers/api/suppliers.api";
import * as inventoryApi from "@/features/inventory/api/inventory.api";
import * as recipesApi from "@/features/recipes/api/recipes.api";
import * as productsApi from "@/features/products/api/products.api";
import * as exportCombined from "../exportCombined";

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

vi.mock("../exportCombined", () => ({
  exportSelectedExcel: vi.fn(),
  exportSelectedOds: vi.fn(),
  exportSelectedCsv: vi.fn(),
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

const rice: Ingredient = {
  id: 1,
  name: "Rice",
  stock: 10000,
  unitId: gram.id,
  unit: gram,
  unitCost: 0.002,
};

const csvFile = (lines: string[], name = "ingredients.csv") =>
  new File([lines.join("\n")], name, { type: "text/csv" });

const pickFile = (files: File[], inputId = "data-file-picker-input") => {
  const input = document.querySelector<HTMLInputElement>(`#${inputId}`);
  expect(input).not.toBeNull();
  fireEvent.change(input!, { target: { files } });
};

/** Opens the format group of a card dialog and switches it to CSV. */
const useCsvFormat = async (
  browser: ReturnType<typeof userEvent.setup>,
  dialog: HTMLElement,
  formatName: string,
) => {
  const format = within(dialog).getByRole("radiogroup", { name: formatName });
  await browser.click(within(format).getByRole("radio", { name: /CSV/ }));
};

/** The wide drop modal, identified by its title text. */
const findDropModal = async (title: string) =>
  (await screen.findByText(title)).closest(
    '[role="dialog"]',
  ) as HTMLElement;

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(unitsApi.listUnits).mockResolvedValue([gram, milliliter]);
  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue([rice]);
  vi.mocked(ingredientsApi.createIngredient).mockImplementation(async (values) => ({
    imported: Array.isArray(values) ? values.length : 1,
    skipped: 0,
  }));
  vi.mocked(suppliersApi.listSuppliers).mockResolvedValue([]);
  vi.mocked(suppliersApi.createSupplier).mockResolvedValue({
    imported: 0,
    skipped: 0,
  });
  vi.mocked(inventoryApi.listInventory).mockResolvedValue([]);
  vi.mocked(recipesApi.listRecipes).mockResolvedValue([]);
  vi.mocked(recipesApi.createRecipe).mockResolvedValue({
    imported: 1,
    skipped: 0,
  });
  vi.mocked(productsApi.createProduct).mockResolvedValue({
    imported: 0,
    updated: 0,
    skipped: 0,
  });
  vi.mocked(exportCombined.exportSelectedExcel).mockResolvedValue("data.xlsx");
  vi.mocked(exportCombined.exportSelectedOds).mockResolvedValue("data.ods");
  vi.mocked(exportCombined.exportSelectedCsv).mockResolvedValue("data.csv");
});

describe("DataPage import flow", () => {
  it("opens the card dialog with the format group and imports a CSV directly", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<DataPage />);

    // Format only governs export: dimmed in import mode.
    expect(screen.getByRole("button", { name: "Excel" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "ODS" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "CSV" })).toBeDisabled();

    await browser.click(screen.getByRole("button", { name: "Ingredients" }));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Import ingredients")).toBeInTheDocument();

    // First impression: the drop zone, not the expected-files list.
    expect(
      within(dialog).getByText("Drop CSV, Excel or ODS files here"),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole("button", { name: "Search the device" }),
    ).toBeInTheDocument();
    expect(within(dialog).queryByText("Expected files")).toBeNull();

    await useCsvFormat(browser, dialog, "Import ingredients format");
    pickFile(
      [csvFile(["name,stock,unit_type", "Milk,2000,VOLUME"])],
      "data-file-picker-csv-ingredients",
    );

    await browser.click(within(dialog).getByRole("button", { name: "Import" }));

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(
      screen.getByText("1 ingredient(s) imported, 0 skipped (duplicate names)."),
    ).toBeInTheDocument();
    expect(ingredientsApi.createIngredient).toHaveBeenCalledWith([
      { name: "Milk", stock: 2000, unitId: milliliter.id },
    ]);
  });

  it("rejects a file whose extension does not match the selected format", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<DataPage />);

    await browser.click(screen.getByRole("button", { name: "Ingredients" }));
    const dialog = await screen.findByRole("dialog");

    // Excel is the default mode, so a .csv file is not accepted there.
    pickFile([csvFile(["name\nMilk"])]);

    expect(
      await within(dialog).findByText(
        "Unsupported format. Use .xlsx, .xls or .ods",
      ),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole("button", { name: "Import" }),
    ).toBeDisabled();
  });

  it("imports an unmatched CSV directly when the card has a single category", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<DataPage />);

    await browser.click(screen.getByRole("button", { name: "Ingredients" }));
    const dialog = await screen.findByRole("dialog");
    await useCsvFormat(browser, dialog, "Import ingredients format");

    pickFile(
      [csvFile(["name,stock,unit_type", "Milk,1000,VOLUME"], "notes.csv")],
      "data-file-picker-csv-ingredients",
    );

    await browser.click(within(dialog).getByRole("button", { name: "Import" }));

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(ingredientsApi.createIngredient).toHaveBeenCalledWith([
      { name: "Milk", stock: 1000, unitId: milliliter.id },
    ]);
  });

  it("rejects mixing Excel and CSV when files are dropped on the cards", async () => {
    renderWithProviders(<DataPage />);

    fireEvent.drop(screen.getByTestId("data-cards"), {
      dataTransfer: {
        files: [csvFile(["name\nMilk"]), new File(["data"], "more.xlsx")],
      },
    });

    const modal = await findDropModal("Review import files");
    expect(
      await within(modal).findByText(
        "Do not mix Excel, ODS and CSV files in the same selection.",
      ),
    ).toBeInTheDocument();
    expect(
      within(modal).getByRole("button", { name: "Accept" }),
    ).toBeDisabled();
  });

  it("always opens the review modal when files are dropped on the cards", async () => {
    renderWithProviders(<DataPage />);

    const cards = screen.getByTestId("data-cards");
    const file = csvFile(["name,description,serving_size,level"], "recipes.csv");

    fireEvent.drop(cards, {
      dataTransfer: { files: [file] },
    });

    const modal = await findDropModal("Review import files");
    expect(
      await within(modal).findByText(/Missing required files/),
    ).toBeInTheDocument();
    expect(
      within(modal).getByRole("button", { name: "Accept" }),
    ).toBeDisabled();
  });

  it("opens the wide drop modal when a file drag starts anywhere on the page", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<DataPage />);

    fireEvent.dragEnter(window, {
      dataTransfer: { types: ["Files"], files: [] },
    });

    const modal = await findDropModal("Review import files");

    // Near full screen: it covers the browser, not just the cards grid.
    expect(modal).toHaveClass("h-[calc(100vh-2rem)]");
    expect(modal).toHaveClass("max-w-[calc(100%-2rem)]");
    expect(
      within(modal).getByText("Drop CSV, Excel or ODS files here"),
    ).toBeInTheDocument();

    // The drop is handled by the modal itself once it is open.
    fireEvent.drop(within(modal).getByText("Drop CSV, Excel or ODS files here"), {
      dataTransfer: {
        files: [
          csvFile(
            ["name,stock,unit_type", "Milk,1000,VOLUME"],
            "ingredients.csv",
          ),
        ],
      },
    });

    expect(
      await within(modal).findByText("Auto-matched: Ingredients"),
    ).toBeInTheDocument();

    const accept = within(modal).getByRole("button", { name: "Accept" });
    expect(accept).toBeEnabled();

    await browser.click(accept);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(ingredientsApi.createIngredient).toHaveBeenCalledWith([
      { name: "Milk", stock: 1000, unitId: milliliter.id },
    ]);
  });

  it("shows one input per category for the recipes card and imports them", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<DataPage />);

    await browser.click(screen.getByRole("button", { name: "Recipes" }));
    const dialog = await screen.findByRole("dialog");
    await useCsvFormat(browser, dialog, "Import recipes format");

    expect(within(dialog).getByLabelText("Recipes file")).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Steps file")).toBeInTheDocument();
    expect(
      within(dialog).getByLabelText("Recipe ingredients file"),
    ).toBeInTheDocument();
    expect(within(dialog).getByText("recipes.csv")).toBeInTheDocument();
    expect(within(dialog).getByText("recipe_steps.csv")).toBeInTheDocument();
    expect(
      within(dialog).getByText("recipe_ingredients.csv"),
    ).toBeInTheDocument();

    const importButton = within(dialog).getByRole("button", {
      name: "Import",
    });
    expect(importButton).toBeDisabled();

    pickFile(
      [
        csvFile(
          ["name,description,serving_size,level", "Pancakes,Easy dish,2,Easy"],
          "recipes.csv",
        ),
      ],
      "data-file-picker-csv-recipes",
    );
    expect(importButton).toBeDisabled();

    pickFile(
      [csvFile(["recipe,instruction", "Pancakes,Mix everything"], "recipe_steps.csv")],
      "data-file-picker-csv-steps",
    );
    expect(importButton).toBeDisabled();

    pickFile(
      [
        csvFile(
          ["recipe,ingredient,quantity,unit", "Pancakes,Rice,100,g"],
          "recipe_ingredients.csv",
        ),
      ],
      "data-file-picker-csv-ingredients",
    );
    expect(importButton).toBeEnabled();

    await browser.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(recipesApi.createRecipe).toHaveBeenCalledTimes(1);
    expect(
      vi.mocked(recipesApi.createRecipe).mock.calls[0][0],
    ).toHaveLength(1);
  });

  it("pre-assigns dropped files to the card's only category", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<DataPage />);

    await browser.click(screen.getByRole("button", { name: "Ingredients" }));
    const picker = await screen.findByRole("dialog");

    fireEvent.drop(within(picker).getByText("Drop CSV, Excel or ODS files here"), {
      dataTransfer: {
        files: [
          csvFile(["name,stock,unit_type", "Milk,1000,VOLUME"], "notes.csv"),
        ],
      },
    });

    const modal = await findDropModal("Drop files for ingredients");

    // The file name does not matter: the card claims it for its category.
    expect(
      await within(modal).findByText(/All files are assigned to Ingredients/),
    ).toBeInTheDocument();
    expect(
      await within(modal).findByText("Assigned: Ingredients"),
    ).toBeInTheDocument();

    const accept = within(modal).getByRole("button", { name: "Accept" });
    expect(accept).toBeEnabled();

    await browser.click(accept);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(ingredientsApi.createIngredient).toHaveBeenCalledWith([
      { name: "Milk", stock: 1000, unitId: milliliter.id },
    ]);
  });

  it("opens the matching dialog when files are dropped on a multi-category card", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<DataPage />);

    await browser.click(screen.getByRole("button", { name: "Recipes" }));
    const picker = await screen.findByRole("dialog");

    fireEvent.drop(within(picker).getByText("Drop CSV, Excel or ODS files here"), {
      dataTransfer: {
        files: [
          csvFile(
            ["name,description,serving_size,level"],
            "recipes.csv",
          ),
        ],
      },
    });

    const modal = await findDropModal("Drop files for recipes");
    expect(
      await within(modal).findByText(/Match every file to a Recipes category/),
    ).toBeInTheDocument();
    expect(
      await within(modal).findByText(/Missing required files/),
    ).toBeInTheDocument();
    expect(
      within(modal).getByRole("button", { name: "Accept" }),
    ).toBeDisabled();
  });
});

describe("DataPage export flow", () => {
  it("selects cards in export mode and exports the selection", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<DataPage />);

    await browser.click(screen.getByRole("button", { name: "Export" }));

    expect(screen.getByRole("button", { name: "Excel" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "ODS" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "CSV" })).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Export selected (0)" }),
    ).toBeDisabled();

    const suppliers = screen.getByRole("button", { name: "Suppliers" });
    await browser.click(suppliers);
    expect(suppliers).toHaveAttribute("aria-pressed", "true");

    await browser.click(screen.getByRole("button", { name: "CSV" }));
    await browser.click(
      screen.getByRole("button", { name: "Export selected (1)" }),
    );

    await waitFor(() =>
      expect(exportCombined.exportSelectedCsv).toHaveBeenCalledWith([
        "suppliers",
      ]),
    );
    expect(await screen.findByText("Export completed")).toBeInTheDocument();
    expect(screen.getByText("File created: data.csv")).toBeInTheDocument();
  });

  it("exports the selection as an OpenDocument spreadsheet", async () => {
    const browser = userEvent.setup();
    renderWithProviders(<DataPage />);

    await browser.click(screen.getByRole("button", { name: "Export" }));

    const suppliers = screen.getByRole("button", { name: "Suppliers" });
    await browser.click(suppliers);

    await browser.click(screen.getByRole("button", { name: "ODS" }));
    await browser.click(
      screen.getByRole("button", { name: "Export selected (1)" }),
    );

    await waitFor(() =>
      expect(exportCombined.exportSelectedOds).toHaveBeenCalledWith([
        "suppliers",
      ]),
    );
    expect(await screen.findByText("Export completed")).toBeInTheDocument();
    expect(screen.getByText("File created: data.ods")).toBeInTheDocument();
  });
});
