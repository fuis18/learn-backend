import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Unit } from "@/features/units";
import StockDialog from "./StockDialog";
import type { Inventory, Quote } from "../types/inventory.types";
import * as inventoryApi from "../api/inventory.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/inventory.api", () => ({
  addInventoryStock: vi.fn(),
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

const flour: Inventory = {
  id: 7,
  name: "Flour bin",
  ingredientId: 1,
  ingredient: { id: 1, name: "Flour" },
  quantity: 500,
  unitId: gram.id,
  unit: gram,
};

const quote: Quote = {
  ingredientId: 1,
  ingredientName: "Flour",
  needed: 1000,
  unit: "g",
  candidates: [
    {
      id: 4,
      supplier: { id: 9, name: "Molino SA" },
      packageQuantity: 100,
      unit: "g",
      price: 0.18,
      packages: 10,
      amount: 1000,
      total: 1.8,
      leftover: 0,
      leftoverValue: 0,
      score: 1.8,
      best: true,
    },
    {
      id: 1,
      supplier: { id: 8, name: "Distribuidora" },
      packageQuantity: 1000,
      unit: "g",
      price: 2.0,
      packages: 1,
      amount: 1000,
      total: 2.0,
      leftover: 0,
      leftoverValue: 0,
      score: 2.0,
      best: false,
    },
  ],
};

const openDialog = async () => {
  renderWithProviders(<StockDialog inventory={flour} />);
  await userEvent.click(await screen.findByRole("button", { name: "+ Stock" }));
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(unitsApi.listUnits).mockResolvedValue([gram, kilogram]);
});

describe("StockDialog", () => {
  it("adds the typed quantity with Custom preselected", async () => {
    vi.mocked(inventoryApi.quoteInventory).mockResolvedValue(quote);
    vi.mocked(inventoryApi.addInventoryStock).mockResolvedValue({
      ...flour,
      quantity: 2500,
    });

    await openDialog();

    // The quote loads on open (the quantity defaults to 1) and Custom —
    // no supplier, total 0 — is the selected row.
    expect(await screen.findByRole("radio", { name: "Custom" })).toBeChecked();
    expect(inventoryApi.quoteInventory).toHaveBeenCalledWith(1, 1, 2);

    await userEvent.clear(screen.getByLabelText("Quantity"));
    await userEvent.type(screen.getByLabelText("Quantity"), "2");
    await userEvent.click(screen.getByRole("button", { name: "Add stock" }));

    // The custom row adds the typed quantity in the selected unit.
    expect(inventoryApi.addInventoryStock).toHaveBeenCalledWith(7, {
      quantity: 2,
      unitId: gram.id,
    });
  });

  it("adds the amount that arrives from the selected supplier", async () => {
    vi.mocked(inventoryApi.quoteInventory).mockResolvedValue(quote);
    vi.mocked(inventoryApi.addInventoryStock).mockResolvedValue({
      ...flour,
      quantity: 1500,
    });

    await openDialog();

    const molino = await screen.findByRole("radio", { name: "Molino SA" });
    await userEvent.click(molino);
    expect(molino).toBeChecked();

    await userEvent.click(screen.getByRole("button", { name: "Add stock" }));

    // No unitId: the amount already arrives in the ingredient's unit.
    expect(inventoryApi.addInventoryStock).toHaveBeenCalledWith(7, {
      quantity: 1000,
    });
    expect(
      await screen.findByText("+1000 g of Flour from Molino SA."),
    ).toBeInTheDocument();
  });

  it("falls back to Custom when the quantity changes", async () => {
    vi.mocked(inventoryApi.quoteInventory).mockResolvedValue(quote);

    await openDialog();

    const molino = await screen.findByRole("radio", { name: "Molino SA" });
    await userEvent.click(molino);
    expect(molino).toBeChecked();

    // A different quantity invalidates the old quote: the selection falls
    // back to Custom while the new comparison loads...
    await userEvent.clear(screen.getByLabelText("Quantity"));
    await userEvent.type(screen.getByLabelText("Quantity"), "500");

    // ...and the refetched table comes back with Custom preselected.
    expect(await screen.findByRole("radio", { name: "Custom" })).toBeChecked();
    expect(screen.getByRole("radio", { name: "Molino SA" })).not.toBeChecked();
    expect(inventoryApi.quoteInventory).toHaveBeenLastCalledWith(1, 500, 2);
  });
});
