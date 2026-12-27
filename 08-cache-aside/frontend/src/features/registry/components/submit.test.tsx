import { StrictMode } from "react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import * as productsApi from "@/features/products/api/products.api";
import * as salesApi from "@/features/sales/api/sales.api";
import type { Product } from "@/features/products/types/products.types";
import RegistryPage from "./RegistryPage";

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

const keyboardWireless: Product = {
  id: 2,
  code: "1002",
  name: "Keyboard Wireless",
  price: 20,
  stock: 3,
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

const CATALOG = [keyboard, keyboardWireless, keycap];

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
  vi.mocked(salesApi.createSale).mockResolvedValue({ id: 1 } as never);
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

const listItems = () =>
  Array.from(
    document.querySelectorAll('[data-slot="combobox-item"]'),
  ) as HTMLElement[];

const sendButton = () => screen.getByRole("button", { name: "Send" });

// Picks the product of the row at `rowIndex` from the similarity list:
// "Keyboard", "Keyboard Wireless" and "Keycap" are the matches of "K".
const pickFromList = async (
  browser: ReturnType<typeof userEvent.setup>,
  rowIndex: number,
  position: number,
) => {
  // An open dropdown marks the rest of the page inert (Base UI), hiding the
  // other rows' inputs from the accessibility tree: close it first.
  await browser.keyboard("{Escape}");
  await browser.click(nameInputs()[rowIndex]);
  await browser.keyboard("K");
  await waitFor(() => expect(listItems()).toHaveLength(3));
  for (let step = 0; step < position; step += 1) {
    await browser.keyboard("{ArrowDown}");
  }
  await browser.keyboard("{Enter}");
};

describe("RegistryPage Send", () => {
  it("posts the sale when every row is valid", async () => {
    const browser = userEvent.setup();
    const { queryClient } = renderPage();
    // The success path refreshes the cached products (the stock changed).
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");

    await browser.click(codeInputs()[0]);
    await browser.keyboard("1001{Enter}");
    await waitFor(() => expect(quantityInputs()[0]).toHaveValue(1));

    await browser.click(sendButton());

    expect(
      await screen.findByRole("dialog", { name: "Successful sale" }),
    ).toBeInTheDocument();
    expect(salesApi.createSale).toHaveBeenCalledWith({
      total: 10,
      items: [{ product_id: 1, quantity: 1, price: 10 }],
    });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["products"] });
    // The registry is cleared for the next sale.
    await waitFor(() => expect(rows()).toHaveLength(1));
  });

  it("refuses a sale whose amount is empty and explains why", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(codeInputs()[0]);
    await browser.keyboard("1001{Enter}");
    await waitFor(() => expect(quantityInputs()[0]).toHaveValue(1));

    // Empty the amount of the row that holds the product.
    await browser.click(quantityInputs()[0]);
    await browser.keyboard("{Control>}a{/Control}{Backspace}");
    expect(quantityInputs()[0].value).toBe("");
    // The cell is only flagged once Send (or Enter) verifies it.
    expect(quantityInputs()[0]).not.toHaveAttribute("aria-invalid");

    await browser.click(sendButton());

    const dialog = await screen.findByRole("dialog", {
      name: "Operation failed",
    });
    expect(dialog).toHaveTextContent("quantity is required");
    // Nothing was sent and the amount is now red.
    expect(salesApi.createSale).not.toHaveBeenCalled();
    expect(quantityInputs()[0]).toHaveAttribute("aria-invalid", "true");
    // The sale stays in the registry for the user to fix.
    expect(rows()).toHaveLength(2);
  });

  it("gives every red input a message of its own", async () => {
    const browser = userEvent.setup();
    renderPage();

    // Row 1: Keyboard accepted, then its name edited → invalid name.
    await browser.click(codeInputs()[0]);
    await browser.keyboard("1001{Enter}");
    await waitFor(() => expect(rows()).toHaveLength(2));
    await browser.click(nameInputs()[0]);
    await browser.keyboard("{Backspace}");
    await waitFor(() => expect(nameInputs()[0]).toHaveValue("Keyboar"));
    expect(nameInputs()[0]).toHaveAttribute("aria-invalid", "true");

    // Row 2: Keyboard Wireless accepted, amount emptied.
    await pickFromList(browser, 1, 2);
    await waitFor(() => expect(rows()).toHaveLength(3));
    await browser.click(quantityInputs()[1]);
    await browser.keyboard("{Control>}a{/Control}{Backspace}");
    expect(quantityInputs()[1].value).toBe("");

    // Row 3: Keycap (2 in stock) with 3 units.
    await pickFromList(browser, 2, 3);
    await waitFor(() => expect(rows()).toHaveLength(4));
    await browser.click(quantityInputs()[2]);
    await browser.keyboard("{ArrowUp}{ArrowUp}");
    expect(quantityInputs()[2]).toHaveValue(3);

    await browser.click(sendButton());

    // One message per red input, listed in the rejection dialog.
    const dialog = await screen.findByRole("dialog", {
      name: "Operation failed",
    });
    expect(dialog).toHaveTextContent(
      'Row 1: "Keyboar" does not match a product',
    );
    expect(dialog).toHaveTextContent(
      "Row 2 (Keyboard Wireless): quantity is required",
    );
    expect(dialog).toHaveTextContent(
      'Insufficient stock for "Keycap": requested 3, available 2',
    );
    expect(salesApi.createSale).not.toHaveBeenCalled();

    // …and the three red inputs are exactly the reported rows. The open
    // dialog marks the rest of the page inert, so query the DOM directly.
    const redInputs = Array.from(
      document.querySelectorAll('input[aria-invalid="true"]'),
    );
    expect(redInputs).toHaveLength(3);
    expect(redInputs).toContain(quantityInputs()[1]);
    expect(redInputs).toContain(quantityInputs()[2]);
    // The first row's invalid cell is its edited name input.
    const editedName = document.querySelector<HTMLInputElement>(
      'tbody tr:first-child input[value="Keyboar"]',
    );
    expect(editedName).not.toBeNull();
    expect(redInputs).toContain(editedName);
  });

  it("sends nothing when the registry is still empty", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(sendButton());

    // A blank row is not a sale: nothing is requested. The page still says
    // why nothing happened, through the same alert as every other failure.
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(salesApi.createSale).not.toHaveBeenCalled();
    expect(
      await screen.findByRole("dialog", { name: "Operation failed" }),
    ).toHaveTextContent("Add at least one valid product before sending.");
    expect(
      screen.queryByRole("dialog", { name: "Successful sale" }),
    ).not.toBeInTheDocument();
  });
});
