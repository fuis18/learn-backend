import { fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import path from "node:path";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Ingredient } from "../types/ingredients.types";
import type { Inventory } from "@/features/inventory/types/inventory.types";
import type { Unit } from "@/features/units";
import IngredientImportDialog from "./IngredientImportDialog";
import * as ingredientsApi from "../api/ingredients.api";
import * as inventoryApi from "@/features/inventory/api/inventory.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/ingredients.api", () => ({
  listIngredients: vi.fn(),
  getIngredient: vi.fn(),
  getIngredientByName: vi.fn(),
  getIngredientByLike: vi.fn(),
  createIngredient: vi.fn(),
  importIngredients: vi.fn(),
  updateIngredient: vi.fn(),
  deleteIngredient: vi.fn(),
}));

vi.mock("@/features/inventory/api/inventory.api", () => ({
  listInventory: vi.fn(),
  listInventoryByIngredient: vi.fn(),
  getInventory: vi.fn(),
  getInventoryByLike: vi.fn(),
  createInventory: vi.fn(),
  updateInventory: vi.fn(),
  deleteInventory: vi.fn(),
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

const pound: Unit = {
  id: 8,
  name: "Pound",
  abbreviation: "lb",
  baseMultiplier: 453.592,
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

const liter: Unit = {
  id: 7,
  name: "Liter",
  abbreviation: "l",
  baseMultiplier: 1000,
  unitType: "VOLUME",
  isPrimary: false,
};

const gallon: Unit = {
  id: 9,
  name: "Gallon",
  abbreviation: "gal",
  baseMultiplier: 3785.41,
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

const dozen: Unit = {
  id: 20,
  name: "Dozen",
  abbreviation: "dozen",
  baseMultiplier: 12,
  unitType: "UNITS",
  isPrimary: false,
};

// Every unit the committed seeds use, so the end-to-end test resolves them.
const units = [gram, kilogram, pound, milliliter, liter, gallon, unit, dozen];

const existingIngredient = (
  id: number,
  name: string,
  definition: Unit,
): Ingredient => ({
  id,
  name,
  stock: 0,
  unitId: definition.id,
  unit: definition,
  pricePerUnit: 0.002,
  presentationCount: 1,
});

const existingPresentation = (
  ingredientId: number,
  packageQuantity: number,
  unitId: number,
): Inventory => ({
  id: 500,
  name: "Existing",
  price: 1,
  ingredientId,
  ingredient: { id: ingredientId, name: "Existing" },
  packageQuantity,
  unitId,
  unit: gram,
});

function csvFile(text: string, name: string): File {
  return new File([text], name, { type: "text/csv" });
}

function setInputFile(selector: string, file: File) {
  const input = document.querySelector<HTMLInputElement>(selector);
  expect(input).not.toBeNull();
  fireEvent.change(input!, { target: { files: [file] } });
}

async function renderOpenDialog({
  data = [],
}: {
  data?: Ingredient[];
} = {}) {
  renderWithProviders(
    <IngredientImportDialog
      currentData={data}
      trigger={<button type="button">Open import</button>}
    />,
  );
  await userEvent.click(await screen.findByText("Open import"));
  expect(await screen.findByText("Import ingredients")).toBeInTheDocument();
  return screen.getByRole("button", { name: "Import" });
}

/** The dialog opens in Excel mode; the CSV tests switch to the two files. */
async function chooseCsvFiles() {
  await userEvent.click(screen.getByRole("radio", { name: /Two files/ }));
}

function selectCsvFiles(ingredients: string, inventory: string) {
  fireEvent.change(screen.getByLabelText("Ingredients file"), {
    target: { files: [csvFile(ingredients, "ingredients.csv")] },
  });
  fireEvent.change(screen.getByLabelText("Inventory file"), {
    target: { files: [csvFile(inventory, "inventory.csv")] },
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(unitsApi.listUnits).mockResolvedValue(units);
  vi.mocked(inventoryApi.listInventory).mockResolvedValue([]);
  vi.mocked(ingredientsApi.importIngredients).mockImplementation(
    async (values) => ({
      imported: values.reduce(
        (total, item) =>
          total + (item.id ? 0 : 1) + (item.presentations?.length ?? 0),
        0,
      ),
      skipped: 0,
    }),
  );
});

describe("IngredientImportDialog", () => {
  it("enables the import only when both csv files are selected", async () => {
    const importButton = await renderOpenDialog();

    await chooseCsvFiles();
    expect(importButton).toBeDisabled();

    fireEvent.change(screen.getByLabelText("Ingredients file"), {
      target: { files: [csvFile("name,unit_type\nRice,MASS", "ingredients.csv")] },
    });
    expect(importButton).toBeDisabled();

    fireEvent.change(screen.getByLabelText("Inventory file"), {
      target: {
        files: [csvFile("ingredient,unit,price", "inventory.csv")],
      },
    });
    expect(importButton).toBeEnabled();
  });

  it("imports both csv files, creating ingredients and their presentations", async () => {
    vi.mocked(inventoryApi.listInventory).mockResolvedValue([
      existingPresentation(1, 1, gram.id),
    ]);

    const importButton = await renderOpenDialog({
      data: [existingIngredient(1, "Rice", gram)],
    });
    await waitFor(() =>
      expect(inventoryApi.listInventory).toHaveBeenCalledTimes(1),
    );
    await chooseCsvFiles();

    selectCsvFiles(
      [
        "id,name,stock,unit_type,primary_unit",
        "1,Rice,1000,MASS,g",
        "2,Milk,500,VOLUME,ml",
      ].join("\n"),
      [
        "ingredient,unit,package_quantity,price",
        "Rice,kg,5,7.50",
        "Milk,l,1,1.20",
        "Rice,kg,5,7.50",
        "Rice,g,1,1.00",
      ].join("\n"),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(
      screen.getByText("3 item(s) imported, 3 skipped (duplicates)."),
    ).toBeInTheDocument();

    // One request carries the new ingredient and every presentation: Rice
    // is already stored, so it is targeted by id and only receives the new
    // presentation; Milk carries its own nested presentation.
    expect(ingredientsApi.importIngredients).toHaveBeenCalledTimes(1);
    expect(ingredientsApi.importIngredients).toHaveBeenCalledWith([
      {
        name: "Milk",
        stock: 500,
        unitId: milliliter.id,
        presentations: [{ price: 1.2, packageQuantity: 1, unitId: liter.id }],
      },
      {
        id: 1,
        presentations: [{ price: 7.5, packageQuantity: 5, unitId: kilogram.id }],
      },
    ]);
  });

  it("resolves the unit from a unitId column", async () => {
    const importButton = await renderOpenDialog();
    await chooseCsvFiles();

    selectCsvFiles(
      ["name,unitId", "Sugar,2"].join("\n"),
      ["ingredient,unit,package_quantity,price"].join("\n"),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(ingredientsApi.importIngredients).toHaveBeenCalledTimes(1);
    expect(ingredientsApi.importIngredients).toHaveBeenCalledWith([
      { name: "Sugar", stock: 0, unitId: gram.id },
    ]);
  });

  it("falls back to the primary unit of the unit_type column", async () => {
    const importButton = await renderOpenDialog();
    await chooseCsvFiles();

    selectCsvFiles(
      ["name,unit_type", "Quinoa,MASS", "Soy sauce,VOLUME"].join("\n"),
      ["ingredient,unit,package_quantity,price"].join("\n"),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(ingredientsApi.importIngredients).toHaveBeenCalledTimes(1);
    expect(ingredientsApi.importIngredients).toHaveBeenCalledWith([
      { name: "Quinoa", stock: 0, unitId: gram.id },
      { name: "Soy sauce", stock: 0, unitId: milliliter.id },
    ]);
  });

  it("shows the real reason a row is rejected without creating anything", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const importButton = await renderOpenDialog();
    await chooseCsvFiles();

    selectCsvFiles(
      ["name,unit", "Flour,kg"].join("\n"),
      ["ingredient,unit,package_quantity,price"].join("\n"),
    );

    await userEvent.click(importButton);

    // The real reason (with the row number) replaces the generic fallback:
    // hiding it made every failed import look the same.
    expect(
      await screen.findByText(/is not a primary unit/),
    ).toBeInTheDocument();
    expect(screen.getByText(/Row 1 \(ingredients\.csv\)/)).toBeInTheDocument();

    // The dialog stays open so the user can fix the file.
    expect(screen.getByText("Import ingredients")).toBeInTheDocument();
    expect(ingredientsApi.importIngredients).not.toHaveBeenCalled();

    const thrown = errorSpy.mock.calls
      .flatMap((call) => call)
      .find((arg) => arg instanceof Error) as Error | undefined;
    expect(thrown?.message).toContain("not a primary unit");
    errorSpy.mockRestore();
  });

  it("rejects unsupported file formats", async () => {
    await renderOpenDialog();

    setInputFile("#ingredient-file-input", csvFile("name", "catalog.txt"));
    expect(
      await screen.findByText("Unsupported format. Use .xlsx, .xls or .ods"),
    ).toBeInTheDocument();

    await chooseCsvFiles();
    fireEvent.change(screen.getByLabelText("Ingredients file"), {
      target: { files: [csvFile("name", "ingredients.txt")] },
    });
    expect(
      await screen.findByText("Unsupported format. Use .csv"),
    ).toBeInTheDocument();
  });

  it("accepts an .ods workbook in excel mode", async () => {
    await renderOpenDialog();

    setInputFile(
      "#ingredient-file-input",
      new File(["ods"], "catalog.ods", {
        type: "application/vnd.oasis.opendocument.spreadsheet",
      }),
    );
    expect(
      await screen.findByText("Selected file: catalog.ods"),
    ).toBeInTheDocument();
  });

  it("imports the committed seed catalog files end to end", async () => {
    const importButton = await renderOpenDialog();
    await chooseCsvFiles();

    const ingredientsPath = path.resolve(
      import.meta.dirname,
      "../../../../../ingredients.csv",
    );
    const inventoryPath = path.resolve(
      import.meta.dirname,
      "../../../../../inventory.csv",
    );
    const ingredientsText = readFileSync(ingredientsPath, "utf8");
    const inventoryText = readFileSync(inventoryPath, "utf8");
    const expectedIngredients =
      ingredientsText.trim().split("\n").length - 1;
    const expectedPresentations = inventoryText.trim().split("\n").length - 1;

    selectCsvFiles(ingredientsText, inventoryText);

    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(
      screen.getByText(
        `${expectedIngredients + expectedPresentations} item(s) imported, 0 skipped (duplicates).`,
      ),
    ).toBeInTheDocument();
    expect(ingredientsApi.importIngredients).toHaveBeenCalledTimes(1);
  });
});
