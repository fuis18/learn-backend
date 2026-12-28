import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Unit } from "@/features/units";
import type { Ingredient } from "@/features/ingredients";
import type { Inventory } from "@/features/inventory";
import type { Supplier } from "@/features/suppliers/types/suppliers.types";
import InventoryImportDialog from "./InventoryImportDialog";
import * as suppliersApi from "@/features/suppliers/api/suppliers.api";
import * as ingredientsApi from "@/features/ingredients/api/ingredients.api";
import * as inventoryApi from "@/features/inventory/api/inventory.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("@/features/suppliers/api/suppliers.api", () => ({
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

const molino: Supplier = {
  id: 10,
  name: "Molino Andino",
  contact_email: "ventas@molino.test",
  phone: "555-0101",
};

const distributor: Supplier = {
  id: 9,
  name: "Distribuidora Lima",
  contact_email: "pedidos@distribuidora.test",
  phone: "",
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

async function openDialogWith(inputId: string, file: File) {
  const browser = userEvent.setup();
  renderWithProviders(
    <InventoryImportDialog
      trigger={<button type="button">Open import</button>}
    />,
  );
  await browser.click(await screen.findByText("Open import"));
  expect(await screen.findByText("Import inventory")).toBeInTheDocument();

  const input = document.querySelector<HTMLInputElement>(`#${inputId}`);
  expect(input).not.toBeNull();
  fireEvent.change(input!, { target: { files: [file] } });

  return screen.getByRole("button", { name: "Import" });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(suppliersApi.listSuppliers).mockResolvedValue([
    molino,
    distributor,
  ]);
  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue([rice]);
  vi.mocked(inventoryApi.listInventory).mockResolvedValue([existingOffer]);
  vi.mocked(unitsApi.listUnits).mockResolvedValue([gram, kilogram]);
  vi.mocked(suppliersApi.createSupplier).mockImplementation(async (values) => ({
    imported: Array.isArray(values) ? values.length : 1,
    skipped: 0,
  }));
});

describe("InventoryImportDialog", () => {
  it("stays disabled until the inventory file is selected", async () => {
    const browser = userEvent.setup();
    renderWithProviders(
      <InventoryImportDialog
        trigger={<button type="button">Open import</button>}
      />,
    );

    await browser.click(await screen.findByText("Open import"));
    expect(await screen.findByText("Import inventory")).toBeInTheDocument();

    expect(screen.getByRole("button", { name: "Import" })).toBeDisabled();

    fireEvent.change(
      document.querySelector<HTMLInputElement>("#inventory-file-input")!,
      {
        target: {
          files: [
            csvFile(
              "supplier,ingredient,package_quantity,unit,price",
              "inventory.csv",
            ),
          ],
        },
      },
    );

    expect(screen.getByRole("button", { name: "Import" })).toBeEnabled();
  });

  it("imports the offers, skipping duplicates", async () => {
    const importButton = await openDialogWith(
      "inventory-file-input",
      csvFile(
        [
          "supplier,ingredient,package_quantity,unit,price",
          "Molino Andino,Rice,5,kg,7.50",
          // Same supplier, ingredient, package and price as the offer
          // already in the catalog: skipped.
          "Distribuidora Lima,Rice,5,kg,7.50",
        ].join("\n"),
        "inventory.csv",
      ),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText("Import complete")).toBeInTheDocument();
    expect(
      screen.getByText("1 offer(s) imported, 1 skipped (duplicates)."),
    ).toBeInTheDocument();

    expect(suppliersApi.createSupplier).toHaveBeenCalledTimes(1);
    expect(suppliersApi.createSupplier).toHaveBeenCalledWith([
      {
        id: molino.id,
        offers: [
          {
            ingredientId: rice.id,
            packageQuantity: 5,
            unitId: kilogram.id,
            price: 7.5,
          },
        ],
      },
    ]);
  });

  it("creates no offer when an ingredient does not exist", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const importButton = await openDialogWith(
      "inventory-file-input",
      csvFile(
        [
          "supplier,ingredient,package_quantity,unit,price",
          "Molino Andino,Quinoa,5,kg,7.50",
        ].join("\n"),
        "inventory.csv",
      ),
    );

    await userEvent.click(importButton);

    expect(
      await screen.findByText(/unknown ingredient "Quinoa"/),
    ).toBeInTheDocument();
    expect(screen.getByText(/Row 1 \(inventory\.csv\)/)).toBeInTheDocument();
    expect(suppliersApi.createSupplier).not.toHaveBeenCalled();
    expect(errorSpy).toHaveBeenCalled();
  });

  it("rejects an offer whose supplier does not exist", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const importButton = await openDialogWith(
      "inventory-file-input",
      csvFile(
        [
          "supplier,ingredient,package_quantity,unit,price",
          "Nobody,Rice,5,kg,7.50",
        ].join("\n"),
        "inventory.csv",
      ),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText(/unknown supplier "Nobody"/)).toBeInTheDocument();
    expect(suppliersApi.createSupplier).not.toHaveBeenCalled();
    expect(errorSpy).toHaveBeenCalled();
  });
});
