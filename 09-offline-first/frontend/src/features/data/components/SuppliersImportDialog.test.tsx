import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Unit } from "@/features/units";
import type { Ingredient } from "@/features/ingredients";
import type { Inventory } from "@/features/inventory";
import type { Supplier } from "../types/suppliers.types";
import SuppliersImportDialog from "./SuppliersImportDialog";
import * as suppliersApi from "../api/suppliers.api";
import * as ingredientsApi from "@/features/ingredients/api/ingredients.api";
import * as inventoryApi from "@/features/inventory/api/inventory.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/suppliers.api", () => ({
  listSuppliers: vi.fn(),
  getSupplier: vi.fn(),
  createSupplier: vi.fn(),
  updateSupplier: vi.fn(),
  deleteSupplier: vi.fn(),
}));

vi.mock("@/features/ingredients/api/ingredients.api", () => ({
  listIngredients: vi.fn(),
  getIngredient: vi.fn(),
  getIngredientByLike: vi.fn(),
  getIngredientByName: vi.fn(),
  createIngredient: vi.fn(),
  updateIngredient: vi.fn(),
  deleteIngredient: vi.fn(),
  addIngredientStock: vi.fn(),
}));

vi.mock("@/features/inventory/api/inventory.api", () => ({
  listInventory: vi.fn(),
  listInventoryBySupplier: vi.fn(),
  getInventoryByLike: vi.fn(),
  getInventory: vi.fn(),
  createInventory: vi.fn(),
  updateInventory: vi.fn(),
  deleteInventory: vi.fn(),
  quoteInventory: vi.fn(),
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

const rice: Ingredient = {
  id: 1,
  name: "Rice",
  stock: 10000,
  unitId: gram.id,
  unit: gram,
  unitCost: 0.0015,
};

const distributor: Supplier = {
  id: 9,
  name: "Distribuidora Lima",
  contact_email: "pedidos@distribuidora.test",
  phone: "",
  created_at: "2026-01-01T00:00:00Z",
};

const existingOffer: Inventory = {
  id: 50,
  name: "Rice — 5 kg",
  price: 7.5,
  ingredientId: rice.id,
  ingredient: { id: rice.id, name: rice.name },
  supplierId: 9,
  supplier: { id: 9, name: distributor.name },
  packageQuantity: 5,
  unitId: kilogram.id,
  unit: kilogram,
};

function csvFile(text: string, name: string): File {
  return new File([text], name, { type: "text/csv" });
}

/** Opens the dialog and drops `file` into the input with `inputId`. The
 *  custom trigger keeps the dialog's own "Import" submit unique. */
async function openDialogWith(inputId: string, file: File) {
  const browser = userEvent.setup();
  renderWithProviders(
    <SuppliersImportDialog
      trigger={<button type="button">Open import</button>}
    />,
  );
  await browser.click(await screen.findByText("Open import"));
  expect(await screen.findByText("Import suppliers")).toBeInTheDocument();

  const input = document.querySelector<HTMLInputElement>(`#${inputId}`);
  expect(input).not.toBeNull();
  fireEvent.change(input!, { target: { files: [file] } });

  return screen.getByRole("button", { name: "Import" });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(suppliersApi.listSuppliers).mockResolvedValue([distributor]);
  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue([rice]);
  vi.mocked(inventoryApi.listInventory).mockResolvedValue([existingOffer]);
  vi.mocked(unitsApi.listUnits).mockResolvedValue([gram, kilogram]);
  vi.mocked(suppliersApi.createSupplier).mockImplementation(async (input) => ({
    ...distributor,
    id: 10,
    ...input,
  }));
  vi.mocked(inventoryApi.createInventory).mockImplementation(
    async (input) => ({
      ...existingOffer,
      id: 51,
      supplierId: input.supplierId,
      ingredientId: input.ingredientId,
      packageQuantity: input.packageQuantity,
      unitId: input.unitId ?? gram.id,
      price: input.price,
    }),
  );
});

describe("SuppliersImportDialog", () => {
  it("stays disabled until the suppliers file is selected", async () => {
    const browser = userEvent.setup();
    renderWithProviders(
      <SuppliersImportDialog
        trigger={<button type="button">Open import</button>}
      />,
    );

    await browser.click(await screen.findByText("Open import"));
    expect(await screen.findByText("Import suppliers")).toBeInTheDocument();

    expect(
      screen.getByRole("button", { name: "Import" }),
    ).toBeDisabled();

    fireEvent.change(
      document.querySelector<HTMLInputElement>("#suppliers-file-input")!,
      { target: { files: [csvFile("name,contact_email", "suppliers.csv")] } },
    );

    expect(
      screen.getByRole("button", { name: "Import" }),
    ).toBeEnabled();
  });

  it("imports the suppliers and their offers, skipping duplicates", async () => {
    const importButton = await openDialogWith(
      "suppliers-file-input",
      csvFile(
        [
          "name,contact_email,phone",
          "Molino Andino,VENTAS@molino.test,555-0101",
          "Distribuidora Lima,pedidos@distribuidora.test,",
        ].join("\n"),
        "suppliers.csv",
      ),
    );

    // The inventory file is optional but this run has one.
    fireEvent.change(
      document.querySelector<HTMLInputElement>("#suppliers-offers-input")!,
      {
        target: {
          files: [
            csvFile(
              [
                "supplier,ingredient,package_quantity,unit,price",
                "Molino Andino,Rice,5,kg,7.50",
                // Same supplier, ingredient, package and price as the
                // offer already in the catalog: skipped.
                "Distribuidora Lima,Rice,5,kg,7.50",
              ].join("\n"),
              "inventory.csv",
            ),
          ],
        },
      },
    );

    await userEvent.click(importButton);

    expect(await screen.findByText("Import complete")).toBeInTheDocument();
    expect(
      screen.getByText(
        "1 supplier(s) and 1 offer(s) imported, 2 skipped (duplicates).",
      ),
    ).toBeInTheDocument();

    // The schema validates the shape; the backend lowercases the address
    // (the service normalizes before storing).
    expect(suppliersApi.createSupplier).toHaveBeenCalledTimes(1);
    expect(suppliersApi.createSupplier).toHaveBeenCalledWith({
      name: "Molino Andino",
      contact_email: "VENTAS@molino.test",
      phone: "555-0101",
    });

    // The offer resolves the supplier just created, the ingredient already
    // in the catalog and "kg" as a compatible unit of the ingredient.
    expect(inventoryApi.createInventory).toHaveBeenCalledTimes(1);
    expect(inventoryApi.createInventory).toHaveBeenCalledWith({
      supplierId: 10,
      ingredientId: rice.id,
      packageQuantity: 5,
      unitId: kilogram.id,
      price: 7.5,
    });
  });

  it("creates the suppliers only when every offer row resolves", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const importButton = await openDialogWith(
      "suppliers-file-input",
      csvFile("name,contact_email\nMolino Andino,ventas@molino.test\n", "suppliers.csv"),
    );

    fireEvent.change(
      document.querySelector<HTMLInputElement>("#suppliers-offers-input")!,
      {
        target: {
          files: [
            csvFile(
              [
                "supplier,ingredient,package_quantity,unit,price",
                "Molino Andino,Quinoa,5,kg,7.50",
              ].join("\n"),
              "inventory.csv",
            ),
          ],
        },
      },
    );

    await userEvent.click(importButton);

    // The row error (with its file and row number) replaces the fallback.
    expect(
      await screen.findByText(/unknown ingredient "Quinoa"/),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Row 1 \(inventory\.csv\)/),
    ).toBeInTheDocument();

    // Nothing was written: the suppliers are created after every row of
    // both files resolves.
    expect(suppliersApi.createSupplier).not.toHaveBeenCalled();
    expect(inventoryApi.createInventory).not.toHaveBeenCalled();
    expect(errorSpy).toHaveBeenCalled();
  });

  it("rejects an offer whose supplier is not part of the import", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const importButton = await openDialogWith(
      "suppliers-file-input",
      csvFile("name,contact_email\nMolino Andino,ventas@molino.test\n", "suppliers.csv"),
    );

    fireEvent.change(
      document.querySelector<HTMLInputElement>("#suppliers-offers-input")!,
      {
        target: {
          files: [
            csvFile(
              [
                "supplier,ingredient,package_quantity,unit,price",
                "Nobody,Rice,5,kg,7.50",
              ].join("\n"),
              "inventory.csv",
            ),
          ],
        },
      },
    );

    await userEvent.click(importButton);

    expect(
      await screen.findByText(/unknown supplier "Nobody"/),
    ).toBeInTheDocument();
    expect(suppliersApi.createSupplier).not.toHaveBeenCalled();
    expect(errorSpy).toHaveBeenCalled();
  });
});
