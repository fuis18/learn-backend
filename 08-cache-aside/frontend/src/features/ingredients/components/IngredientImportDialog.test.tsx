import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import path from "node:path";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Ingredient } from "../types/ingredients.types";
import type { Unit } from "@/features/units";
import IngredientImportDialog from "./IngredientImportDialog";
import * as ingredientsApi from "../api/ingredients.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/ingredients.api", () => ({
  listIngredients: vi.fn(),
  getIngredient: vi.fn(),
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

const unit: Unit = {
  id: 19,
  name: "Unit",
  abbreviation: "unit",
  baseMultiplier: 1,
  unitType: "UNITS",
  isPrimary: true,
};

const units = [gram, kilogram, milliliter, unit];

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

function csvFile(text: string, name = "ingredients.csv"): File {
  return new File([text], name, { type: "text/csv" });
}

function selectFile(file: File) {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]');
  expect(input).not.toBeNull();
  fireEvent.change(input!, { target: { files: [file] } });
}

async function renderOpenDialog(currentData: Ingredient[] = []) {
  renderWithProviders(
    <IngredientImportDialog
      currentData={currentData}
      trigger={<button type="button">Open import</button>}
    />,
  );
  await userEvent.click(await screen.findByText("Open import"));
  expect(await screen.findByText("Import ingredients")).toBeInTheDocument();
  return screen.getByRole("button", { name: "Import" });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(unitsApi.listUnits).mockResolvedValue(units);
  vi.mocked(ingredientsApi.createIngredient).mockResolvedValue(
    existingIngredient(99, "Imported", gram),
  );
});

describe("IngredientImportDialog", () => {
  it("imports the rows of a catalog csv, skipping duplicates", async () => {
    // Same columns as the exported ingredients.csv.
    const importButton = await renderOpenDialog([
      existingIngredient(1, "Rice", gram),
    ]);

    selectFile(
      csvFile(
        [
          "id,name,stock,unit_type,primary_unit",
          "1,Rice,1000,MASS,g",
          "2,Milk,500,VOLUME,ml",
          "3,Egg,12,UNITS,unit",
          "4,Rice,999,MASS,g",
        ].join("\n"),
      ),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(
      screen.getByText(
        "2 ingredient(s) imported, 2 skipped (duplicate names).",
      ),
    ).toBeInTheDocument();

    expect(ingredientsApi.createIngredient).toHaveBeenCalledTimes(2);
    expect(ingredientsApi.createIngredient).toHaveBeenNthCalledWith(1, {
      name: "Milk",
      stock: 500,
      unitId: milliliter.id,
    });
    expect(ingredientsApi.createIngredient).toHaveBeenNthCalledWith(2, {
      name: "Egg",
      stock: 12,
      unitId: unit.id,
    });
  });

  it("resolves the unit from a unitId column", async () => {
    const importButton = await renderOpenDialog();

    selectFile(csvFile(["name,unitId", "Sugar,2"].join("\n")));

    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(ingredientsApi.createIngredient).toHaveBeenCalledTimes(1);
    expect(ingredientsApi.createIngredient).toHaveBeenCalledWith({
      name: "Sugar",
      stock: 0,
      unitId: gram.id,
    });
  });

  it("falls back to the primary unit of the unit_type column", async () => {
    const importButton = await renderOpenDialog();

    selectFile(
      csvFile(
        ["name,unit_type", "Quinoa,MASS", "Soy sauce,VOLUME"].join("\n"),
      ),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(ingredientsApi.createIngredient).toHaveBeenCalledTimes(2);
    expect(ingredientsApi.createIngredient).toHaveBeenNthCalledWith(1, {
      name: "Quinoa",
      stock: 0,
      unitId: gram.id,
    });
    expect(ingredientsApi.createIngredient).toHaveBeenNthCalledWith(2, {
      name: "Soy sauce",
      stock: 0,
      unitId: milliliter.id,
    });
  });

  it("rejects a non-primary unit without creating anything", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const importButton = await renderOpenDialog();

    selectFile(csvFile(["name,unit", "Flour,kg"].join("\n")));

    await userEvent.click(importButton);

    // The real reason (with the row number) replaces the generic fallback:
    // hiding it made every failed import look the same.
    expect(
      await screen.findByText(/is not a primary unit/),
    ).toBeInTheDocument();
    expect(screen.getByText(/Row 1 \(ingredients\.csv\)/)).toBeInTheDocument();

    // The dialog stays open so the user can fix the file.
    expect(screen.getByText("Import ingredients")).toBeInTheDocument();
    expect(ingredientsApi.createIngredient).not.toHaveBeenCalled();

    const thrown = errorSpy.mock.calls
      .flatMap((call) => call)
      .find((arg) => arg instanceof Error) as Error | undefined;
    expect(thrown?.message).toContain("not a primary unit");
    errorSpy.mockRestore();
  });

  it("rejects unsupported file formats", async () => {
    await renderOpenDialog();

    selectFile(csvFile("name,unit\nFlour,kg", "ingredients.txt"));

    expect(
      await screen.findByText("Unsupported format. Use .csv, .xlsx or .xls"),
    ).toBeInTheDocument();
    expect(ingredientsApi.createIngredient).not.toHaveBeenCalled();
  });

  it("imports the committed seed catalog file end to end", async () => {
    const importButton = await renderOpenDialog();

    const seedPath = path.resolve(
      import.meta.dirname,
      "../../../../../ingredients.csv",
    );
    const text = readFileSync(seedPath, "utf8");
    const expected = text.trim().split("\n").length - 1;

    selectFile(new File([text], "ingredients.csv", { type: "text/csv" }));
    await userEvent.click(importButton);

    expect(await screen.findByText("Import completed")).toBeInTheDocument();
    expect(ingredientsApi.createIngredient).toHaveBeenCalledTimes(expected);
  });
});
