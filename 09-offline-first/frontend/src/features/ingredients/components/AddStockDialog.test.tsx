import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Unit } from "@/features/units";
import AddStockDialog from "./AddStockDialog";
import type { Ingredient } from "../types/ingredients.types";
import type { Quote } from "@/features/inventory";
import * as ingredientsApi from "../api/ingredients.api";
import * as inventoryApi from "@/features/inventory/api/inventory.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/ingredients.api", () => ({
  addIngredientStock: vi.fn(),
}));

vi.mock("@/features/inventory/api/inventory.api", () => ({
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

const flour: Ingredient = {
  id: 1,
  name: "Flour",
  stock: 50000,
  unitId: gram.id,
  unit: gram,
  unitCost: 0.002,
};

const quote: Quote = {
  ingredientId: flour.id,
  ingredientName: flour.name,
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
  renderWithProviders(<AddStockDialog ingredient={flour} />);
  await userEvent.click(
    await screen.findByRole("button", { name: "Add stock" }),
  );
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(unitsApi.listUnits).mockResolvedValue([gram, kilogram]);
});

describe("AddStockDialog", () => {
  it("adds the typed quantity with Custom preselected", async () => {
    vi.mocked(inventoryApi.quoteInventory).mockResolvedValue(quote);
    vi.mocked(ingredientsApi.addIngredientStock).mockResolvedValue(flour);

    await openDialog();

    // The quote loads on open (the quantity defaults to 1) and Custom —
    // no supplier, total 0 — is the selected row.
    expect(await screen.findByRole("radio", { name: "Custom" })).toBeChecked();
    expect(inventoryApi.quoteInventory).toHaveBeenCalledWith(1, 1, 2);

    await userEvent.clear(screen.getByLabelText("Quantity"));
    await userEvent.type(screen.getByLabelText("Quantity"), "2");
    await userEvent.click(screen.getByRole("button", { name: "Add stock" }));

    // The custom row adds the typed quantity in the selected unit.
    expect(ingredientsApi.addIngredientStock).toHaveBeenCalledWith(1, {
      quantity: 2,
      unitId: gram.id,
    });
  });

  it("adds the amount that arrives from the selected supplier", async () => {
    vi.mocked(inventoryApi.quoteInventory).mockResolvedValue(quote);
    vi.mocked(ingredientsApi.addIngredientStock).mockResolvedValue(flour);

    await openDialog();

    const molino = await screen.findByRole("radio", { name: "Molino SA" });
    await userEvent.click(molino);
    expect(molino).toBeChecked();

    await userEvent.click(screen.getByRole("button", { name: "Add stock" }));

    // No unitId: the amount already arrives in the ingredient's unit.
    expect(ingredientsApi.addIngredientStock).toHaveBeenCalledWith(1, {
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
