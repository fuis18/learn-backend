import { StrictMode } from "react";
import { QueryClient } from "@tanstack/react-query";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Unit } from "@/features/units";
import type { Inventory } from "@/features/inventory";
import type { Ingredient } from "../types/ingredients.types";
import IngredientsPage from "./IngredientsPage";
import * as ingredientsApi from "../api/ingredients.api";
import * as inventoryApi from "@/features/inventory/api/inventory.api";
import * as unitsApi from "@/features/units/api/units.api";

vi.mock("../api/ingredients.api", () => ({
  listIngredients: vi.fn(),
  getIngredient: vi.fn(),
  getIngredientByLike: vi.fn(),
  getIngredientByName: vi.fn(),
  createIngredient: vi.fn(),
  importIngredients: vi.fn(),
  updateIngredient: vi.fn(),
  deleteIngredient: vi.fn(),
}));

vi.mock("@/features/inventory/api/inventory.api", () => ({
  listInventory: vi.fn(),
  listInventoryByIngredient: vi.fn(),
  getInventoryByLike: vi.fn(),
  getInventory: vi.fn(),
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
  pricePerUnit: 0.002,
  presentationCount: 2,
};

const milk: Ingredient = {
  id: 2,
  name: "Milk",
  stock: 1000,
  unitId: milliliter.id,
  unit: milliliter,
  pricePerUnit: 0.001,
  presentationCount: 1,
};

const presentations: Inventory[] = [
  {
    id: 101,
    name: "All-purpose flour — 1000 g",
    price: 2.0,
    ingredientId: flour.id,
    ingredient: { id: flour.id, name: flour.name },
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
        presentations.filter((item) => item.ingredientId === ingredientId),
      ),
  );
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
    // presentations are revealed by the accordion, so neither column
    // exists anymore.
    expect(
      screen.queryByRole("columnheader", { name: "Base unit" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("columnheader", { name: "Presentations" }),
    ).not.toBeInTheDocument();

    // The stock cell shows the quantity in the base unit.
    expect(screen.getByText("50,000 g")).toBeInTheDocument();
    expect(screen.getByText("1,000 ml")).toBeInTheDocument();
  });

  it("expands a row into the presentations of that ingredient", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");
    await browser.click(screen.getByText("All-purpose flour"));

    const panel = screen.getByTestId("ingredient-presentations-row");

    // The panel fetches only this ingredient's presentations.
    expect(inventoryApi.listInventoryByIngredient).toHaveBeenCalledWith(
      flour.id,
    );
    expect(inventoryApi.listInventory).not.toHaveBeenCalled();

    // Both flour packages are inside…
    expect(await within(panel).findByText("1000 g")).toBeInTheDocument();
    expect(within(panel).getByText("5 kg")).toBeInTheDocument();
    expect(within(panel).getByText("$2.00")).toBeInTheDocument();
    expect(within(panel).getByText("$15.00")).toBeInTheDocument();
    // …and the presentations of the other ingredient are not.
    expect(within(panel).queryByText("1000 ml")).not.toBeInTheDocument();

    expect(within(panel).getByRole("button", { name: "+ Add" })).toBeInTheDocument();
  });

  it("loads only ingredients until a row is hovered or opened", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");

    // Entering the page fetches the ingredients, not the inventory catalog.
    expect(inventoryApi.listInventory).not.toHaveBeenCalled();
    expect(inventoryApi.listInventoryByIngredient).not.toHaveBeenCalled();

    // Hovering prefetches the row's presentations…
    await browser.hover(screen.getByText("All-purpose flour"));
    await waitFor(() =>
      expect(inventoryApi.listInventoryByIngredient).toHaveBeenCalledWith(
        flour.id,
      ),
    );

    // …so opening the accordion reuses them instead of fetching again.
    await browser.click(screen.getByText("All-purpose flour"));

    const panel = screen.getByTestId("ingredient-presentations-row");
    expect(await within(panel).findByText("1000 g")).toBeInTheDocument();
    expect(inventoryApi.listInventoryByIngredient).toHaveBeenCalledTimes(1);
  });

  it("names the ingredient in the create-presentation dialog", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");
    await browser.click(screen.getByText("All-purpose flour"));

    const panel = screen.getByTestId("ingredient-presentations-row");
    await browser.click(within(panel).getByRole("button", { name: "+ Add" }));

    // The form has no ingredient field: the row that opened it is the one.
    expect(
      await screen.findByRole("dialog", { name: "Item All-purpose flour" }),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText("Ingredient")).not.toBeInTheDocument();
  });

  it("toggles the panel from the chevron in the stock cell", async () => {
    const browser = userEvent.setup();
    renderPage();

    await screen.findByText("All-purpose flour");

    const flourRow = screen.getByText("All-purpose flour").closest("tr");
    expect(flourRow).not.toBeNull();

    const toggle = within(flourRow as HTMLElement).getByRole("button", {
      name: "Show presentations",
    });
    expect(toggle).toHaveAttribute("aria-expanded", "false");

    await browser.click(toggle);

    expect(screen.getByTestId("ingredient-presentations-row")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Hide presentations" }),
    ).toHaveAttribute("aria-expanded", "true");

    await browser.click(screen.getByRole("button", { name: "Hide presentations" }));

    expect(
      screen.queryByTestId("ingredient-presentations-row"),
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
      screen.queryByTestId("ingredient-presentations-row"),
    ).not.toBeInTheDocument();
  });
});
