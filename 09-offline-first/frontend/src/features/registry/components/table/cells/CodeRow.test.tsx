import { StrictMode } from "react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import * as productsApi from "@/features/products/api/products.api";
import * as salesApi from "@/features/sales/api/sales.api";
import type { Product } from "@/features/products/types/products.types";
import RegistryPage from "../../RegistryPage";

vi.mock("@/features/products/api/products.api", () => ({
  getProductByLike: vi.fn(),
  getProductByName: vi.fn(),
  getProductByCode: vi.fn(),
}));

// The registry barrel re-exports this leaf, so mocking it covers the
// `createSale` call of `submitRegistrySale`. Every export is listed because
// loading the barrel also pulls `SalesPage` → `useSales` / dialogs, which
// import the other functions by name.
vi.mock("@/features/sales/api/sales.api", () => ({
  listSales: vi.fn(),
  getSaleItems: vi.fn(),
  createSale: vi.fn(),
  exportSales: vi.fn(),
  createSaleReport: vi.fn(),
  getSaleReport: vi.fn(),
  cancelSaleReport: vi.fn(),
  deleteSale: vi.fn(),
}));

const keyboard: Product = {
  id: 1,
  code: "1001",
  name: "Keyboard",
  price: 10,
  stock: 5,
  items: [],
};

const keycap: Product = {
  id: 3,
  code: "1003",
  name: "Keycap",
  price: 4,
  stock: 2,
  items: [],
};

const CATALOG = [keyboard, keycap];

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(productsApi.getProductByLike).mockImplementation(async (like) =>
    CATALOG.filter((product) =>
      product.name.toLowerCase().includes(like.toLowerCase()),
    ),
  );
  vi.mocked(productsApi.getProductByName).mockImplementation(async (name) =>
    // The API is typed as always resolving to a product (its index access
    // has no `noUncheckedIndexedAccess`), while the runtime can miss: the
    // cast only satisfies that declared type, `undefined` still flows.
    CATALOG.find(
      (product) => product.name.toLowerCase() === name.toLowerCase(),
    ) as Product,
  );
  vi.mocked(productsApi.getProductByCode).mockImplementation(async (code) =>
    CATALOG.find((product) => product.code === code) as Product,
  );
});

const renderPage = () =>
  renderWithProviders(
    <StrictMode>
      <RegistryPage />
    </StrictMode>,
  );

const rows = () => Array.from(document.querySelectorAll("tbody tr"));

const nameInputs = () => screen.getAllByRole("combobox") as HTMLInputElement[];

const quantityInputs = () =>
  document.querySelectorAll<HTMLInputElement>('input[type="number"]');

const codeInputs = () => screen.getAllByRole("textbox") as HTMLInputElement[];

describe("CodeRow", () => {
  it("accepts the product with Enter and opens a new empty row", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(codeInputs()[0]);
    await browser.keyboard("1001{Enter}");

    await waitFor(() => expect(quantityInputs()[0]).toHaveValue(1));
    // The code stays on the row, one empty row follows it and the focus
    // lands on its name (the default preference column).
    expect(codeInputs()[0]).toHaveValue("1001");
    expect(rows()).toHaveLength(2);
    expect(nameInputs()[1]).toHaveValue("");
    expect(nameInputs()[1]).toHaveFocus();
  });

  it("accepts the product with Tab without creating a row", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(codeInputs()[0]);
    await browser.keyboard("1001{Tab}");

    await waitFor(() => expect(quantityInputs()[0]).toHaveValue(1));
    // Tab fills the row in place: no empty row is appended.
    expect(rows()).toHaveLength(1);
    expect(codeInputs()[0]).toHaveValue("1001");
    // The native Tab move takes the focus to the next field of the same row
    // (in this registry the quantity column comes before the name).
    expect(quantityInputs()[0]).toHaveFocus();
  });

  it("bumps the quantity when the same code is typed again", async () => {
    const browser = userEvent.setup();
    renderPage();

    // First code → one unit and an empty row behind it.
    await browser.click(codeInputs()[0]);
    await browser.keyboard("1001{Enter}");
    await waitFor(() => expect(rows()).toHaveLength(2));

    // The same code in the empty row only adds a unit.
    await browser.click(codeInputs()[1]);
    await browser.keyboard("1001{Enter}");
    await waitFor(() => expect(quantityInputs()[0]).toHaveValue(2));

    expect(rows()).toHaveLength(2);
    expect(quantityInputs()[1].value).toBe("");
    // The current row was cleared and keeps the focus.
    expect(codeInputs()[1]).toHaveFocus();
    expect(codeInputs()[1]).toHaveValue("");
  });

  it("submits the sale when Enter hits an empty code of a filled registry", async () => {
    const browser = userEvent.setup();
    renderPage();

    // One valid line…
    await browser.click(codeInputs()[0]);
    await browser.keyboard("1001{Enter}");
    await waitFor(() => expect(rows()).toHaveLength(2));

    // …and Enter on the empty code of the row below sends everything.
    await browser.click(codeInputs()[1]);
    await browser.keyboard("{Enter}");

    expect(
      await screen.findByRole("dialog", { name: "Successful sale" }),
    ).toBeInTheDocument();
    expect(salesApi.createSale).toHaveBeenCalledWith({
      total: 10,
      items: [{ product_id: 1, quantity: 1, price: 10 }],
    });
    expect(rows()).toHaveLength(1);
  });

  it("does nothing with Enter on an empty code and no valid rows", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(codeInputs()[0]);
    await browser.keyboard("{Enter}");

    // No valid line → no submit, no dialog, no extra row.
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(
      screen.queryByRole("dialog", { name: "Successful sale" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("dialog", { name: "Operation failed" }),
    ).not.toBeInTheDocument();
    expect(rows()).toHaveLength(1);
  });
});
