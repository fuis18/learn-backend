import { StrictMode } from "react";
import { QueryClient } from "@tanstack/react-query";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Unit } from "@/features/units";
import type { Inventory, Quote } from "@/features/inventory";
import type { Ingredient } from "../types/ingredients.types";
import IngredientsPage from "./IngredientsPage";
import * as ingredientsApi from "../api/ingredients.api";
import * as inventoryApi from "@/features/inventory/api/inventory.api";
import * as suppliersApi from "@/features/suppliers/api/suppliers.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/ingredients.api", () => ({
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
  listInventoryByIngredient: vi.fn(),
  getInventoryByLike: vi.fn(),
  getInventory: vi.fn(),
  createInventory: vi.fn(),
  updateInventory: vi.fn(),
  deleteInventory: vi.fn(),
  quoteInventory: vi.fn(),
}));

vi.mock("@/features/suppliers/api/suppliers.api", () => ({
  listSuppliers: vi.fn(),
  getSupplier: vi.fn(),
  createSupplier: vi.fn(),
  updateSupplier: vi.fn(),
  deleteSupplier: vi.fn(),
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

const flour: Ingredient = {
  id: 1,
  name: "All-purpose flour",
  stock: 50000,
  unitId: gram.id,
  unit: gram,
  unitCost: 0.002,
};

const milk: Ingredient = {
  id: 2,
  name: "Milk",
  stock: 1000,
  unitId: milliliter.id,
  unit: milliliter,
  unitCost: 0.001,
};

const offers: Inventory[] = [
  {
    id: 101,
    name: "All-purpose flour — 1000 g",
    price: 2.0,
    ingredientId: flour.id,
    ingredient: { id: flour.id, name: flour.name },
    supplierId: 7,
    supplier: { id: 7, name: "Molino Andino" },
    packageQuantity: 1000,
    unitId: gram.id,
    unit: gram,
  },
  {
    id: 102,
    name: "All-purpose flour — 5 kg",
    price: 15.0,
    ingredientId: flour.id,
    ingredient: { id: flour.id, name: flour.name },
    supplierId: 8,
    supplier: { id: 8, name: "Mercado Mayorista" },
    packageQuantity: 5,
    unitId: kilogram.id,
    unit: kilogram,
  },
  {
    id: 103,
    name: "Milk — 1000 ml",
    price: 1.5,
    ingredientId: milk.id,
    ingredient: { id: milk.id, name: milk.name },
    supplierId: 7,
    supplier: { id: 7, name: "Molino Andino" },
    packageQuantity: 1000,
    unitId: milliliter.id,
    unit: milliliter,
  },
];

// gcTime stays positive so the inert hover prefetch survives until the row
// opens (StrictMode unmounts the panel right after its first mount).
const renderPage = () =>
  renderWithProviders(
    <StrictMode>
      <IngredientsPage />
    </StrictMode>,
    {
      queryClient: new QueryClient({
        defaultOptions: {
          queries: { retry: false, gcTime: 5 * 60_000 },
          mutations: { retry: false },
        },
      }),
    },
  );

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(ingredientsApi.listIngredients).mockResolvedValue(
    structuredClone([flour, milk]),
  );
  vi.mocked(inventoryApi.listInventory).mockResolvedValue([]);
  vi.mocked(inventoryApi.listInventoryByIngredient).mockImplementation(
    async (ingredientId) =>
      structuredClone(
        offers.filter((item) => item.ingredientId === ingredientId),
      ),
  );
  // StockQuoteSection (inside AddStockDialog) debounces a quote call and
  // chains .then on whatever this mock returns: without a value the timer
  // would crash on undefined after the test finished.
  vi.mocked(inventoryApi.quoteInventory).mockResolvedValue({
    ingredientId: flour.id,
    ingredientName: flour.name,
    needed: 1,
    unit: gram.abbreviation,
    candidates: [],
  } satisfies Quote);
  vi.mocked(suppliersApi.listSuppliers).mockResolvedValue([]);
  vi.mocked(unitsApi.listUnits).mockResolvedValue(
    structuredClone([gram, kilogram, milliliter]),
  );
});

describe("IngredientsPage", () => {
  it("shows the stock, price per unit and action columns only", async () => {
    renderPage();

    await screen.findByText("All-purpose flour");

    expect(screen.getByRole("columnheader", { name: "Stock" })).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Price / unit" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "Action" })).toBeInTheDocument();

    // The base unit lives inside "Price / unit" ($0.002 / g) and the
    // offers are revealed by the accordion, so neither column exists.
    expect(
      screen.queryByRole("columnheader", { name: "Base unit" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("columnheader", { name: "Offers" }),
    ).not.toBeInTheDocument();

    // The stock cell shows the quantity in the base unit.
    expect(screen.getByText("50,000 g")).toBeInTheDocument();
    expect(screen.getByText("1,000 ml")).toBeInTheDocument();
  });

  it("expands a row into the offers of that ingredient", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");
    await browser.click(screen.getByText("All-purpose flour"));

    const panel = screen.getByTestId("ingredient-offers-row");

    // The panel fetches only this ingredient's offers.
    expect(inventoryApi.listInventoryByIngredient).toHaveBeenCalledWith(
      flour.id,
    );
    expect(inventoryApi.listInventory).not.toHaveBeenCalled();

    // Both flour packages are inside…
    expect(await within(panel).findByText("1000 g")).toBeInTheDocument();
    expect(within(panel).getByText("5 kg")).toBeInTheDocument();
    expect(within(panel).getByText("$2.00")).toBeInTheDocument();
    expect(within(panel).getByText("$15.00")).toBeInTheDocument();
    // …and the offers of the other ingredient are not.
    expect(within(panel).queryByText("1000 ml")).not.toBeInTheDocument();

    expect(within(panel).getByRole("button", { name: "+ Add" })).toBeInTheDocument();
  });

  it("loads only ingredients until a row is hovered or opened", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");

    // Entering the page fetches the ingredients, not the offers catalog.
    expect(inventoryApi.listInventory).not.toHaveBeenCalled();
    expect(inventoryApi.listInventoryByIngredient).not.toHaveBeenCalled();

    // Hovering prefetches the row's offers…
    await browser.hover(screen.getByText("All-purpose flour"));
    await waitFor(() =>
      expect(inventoryApi.listInventoryByIngredient).toHaveBeenCalledWith(
        flour.id,
      ),
    );

    // …so opening the accordion reuses them instead of fetching again.
    await browser.click(screen.getByText("All-purpose flour"));

    const panel = screen.getByTestId("ingredient-offers-row");
    expect(await within(panel).findByText("1000 g")).toBeInTheDocument();
    expect(inventoryApi.listInventoryByIngredient).toHaveBeenCalledTimes(1);
  });

  it("shows the on-hand stock in the row and the Add stock action in the panel", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");
    await browser.click(screen.getByText("All-purpose flour"));

    const panel = screen.getByTestId("ingredient-offers-row");

    // The on-hand stock lives in the row's own cell — the panel lists the
    // offers of the ingredient — while the panel carries the action that
    // adds to it.
    const row = screen.getByText("All-purpose flour").closest("tr");
    expect(row).not.toBeNull();
    expect(
      within(row as HTMLElement).getByText("50,000 g"),
    ).toBeInTheDocument();
    expect(
      within(panel).getByRole("button", { name: "Add stock" }),
    ).toBeInTheDocument();
  });

  it("names the ingredient in the create-offer dialog", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");
    await browser.click(screen.getByText("All-purpose flour"));

    const panel = screen.getByTestId("ingredient-offers-row");
    await browser.click(within(panel).getByRole("button", { name: "+ Add" }));

    // The form has no ingredient field: the row that opened it is the one.
    expect(
      await screen.findByRole("dialog", { name: "Add offer: All-purpose flour" }),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText("Ingredient")).not.toBeInTheDocument();
    // The supplier is the one field an offer cannot exist without.
    expect(screen.getByLabelText("Supplier")).toBeInTheDocument();
  });

  it("toggles the panel from the chevron in the stock cell", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");

    const flourRow = screen.getByText("All-purpose flour").closest("tr");
    expect(flourRow).not.toBeNull();

    const toggle = within(flourRow as HTMLElement).getByRole("button", {
      name: "Show offers",
    });
    expect(toggle).toHaveAttribute("aria-expanded", "false");

    await browser.click(toggle);

    expect(screen.getByTestId("ingredient-offers-row")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Hide offers" }),
    ).toHaveAttribute("aria-expanded", "true");

    await browser.click(screen.getByRole("button", { name: "Hide offers" }));

    expect(
      screen.queryByTestId("ingredient-offers-row"),
    ).not.toBeInTheDocument();
  });

  it("keeps the panel closed when an action button is clicked", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");

    // Edit lives in the actions cell of the first row: clicking it must
    // open the dialog, not the accordion.
    await browser.click(screen.getAllByRole("button", { name: "Edit" })[0]);

    expect(
      screen.queryByTestId("ingredient-offers-row"),
    ).not.toBeInTheDocument();
  });
});
