import { StrictMode } from "react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import * as productsApi from "@/features/products/api/products.api";
import type { Product } from "@/features/products/types/products.types";
import RegistryPage from "../../RegistryPage";

vi.mock("@/features/products/api/products.api", () => ({
  getProductByLike: vi.fn(),
  getProductByName: vi.fn(),
  getProductByCode: vi.fn(),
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
  // The server filters by containment (SQL ILIKE) and caps at 20 rows.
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

const listItems = () =>
  Array.from(
    document.querySelectorAll('[data-slot="combobox-item"]'),
  ) as HTMLElement[];

// The dropdown item showing the given product name (the first span of the
// item holds the name, the second one the price).
const itemNamed = (name: string): HTMLElement => {
  const item = listItems().find(
    (candidate) => candidate.querySelector("span")?.textContent === name,
  );
  if (!item) throw new Error(`no list item named "${name}"`);
  return item;
};

const nameInputs = () => screen.getAllByRole("combobox") as HTMLInputElement[];

const quantityInputs = () =>
  document.querySelectorAll<HTMLInputElement>('input[type="number"]');

const codeInputs = () => screen.getAllByRole("textbox") as HTMLInputElement[];

// Opens the similarity list of the first row's name with "K": the catalog
// matches Keyboard, Keyboard Wireless and Keycap.
const openSimilarityList = async (browser: ReturnType<typeof userEvent.setup>) => {
  await browser.click(nameInputs()[0]);
  await browser.keyboard("K");
  await waitFor(() => expect(listItems()).toHaveLength(3));
};

const acceptKeyboardWithEnter = async (
  browser: ReturnType<typeof userEvent.setup>,
) => {
  await openSimilarityList(browser);
  await browser.keyboard("{ArrowDown}{Enter}");
  await waitFor(() => expect(rows()).toHaveLength(2));
};

describe("NameRow similarity list", () => {
  it("moves the highlight with the arrows, apart from the preselected item", async () => {
    const browser = userEvent.setup();
    renderPage();

    await openSimilarityList(browser);

    // Nothing is highlighted until the arrows are used.
    expect(listItems()[0]).not.toHaveAttribute("data-highlighted");

    await browser.keyboard("{ArrowDown}");
    const [first, second, third] = listItems();
    // The accent background of an item is keyed on data-highlighted…
    expect(first).toHaveAttribute("data-highlighted");
    expect(first.className).toContain("data-highlighted:bg-accent");
    expect(second).not.toHaveAttribute("data-highlighted");
    expect(third).not.toHaveAttribute("data-highlighted");

    await browser.keyboard("{ArrowDown}");
    expect(first).not.toHaveAttribute("data-highlighted");
    expect(second).toHaveAttribute("data-highlighted");

    await browser.keyboard("{ArrowUp}");
    expect(first).toHaveAttribute("data-highlighted");
    expect(second).not.toHaveAttribute("data-highlighted");
  });

  it("keeps the highlighted background apart from the preselected item", async () => {
    const browser = userEvent.setup();
    renderPage();

    // Keyboard is bound to the row: its list item carries the check mark.
    await acceptKeyboardWithEnter(browser);
    await browser.click(nameInputs()[0]);
    await waitFor(() => expect(listItems()).toHaveLength(2));

    const [keyboardItem, wirelessItem] = listItems();
    expect(keyboardItem).toHaveTextContent("Keyboard");
    expect(keyboardItem).toHaveAttribute("data-selected");
    expect(keyboardItem.querySelector("svg")).not.toBeNull();
    expect(keyboardItem).not.toHaveAttribute("data-highlighted");

    // The first arrow lands on the preselected item: selected *and*
    // highlighted are independent states…
    await browser.keyboard("{ArrowDown}");
    expect(keyboardItem).toHaveAttribute("data-highlighted");

    // …and moving past it highlights the other item while the preselected
    // one keeps its check and loses the accent background.
    await browser.keyboard("{ArrowDown}");
    expect(wirelessItem).toHaveAttribute("data-highlighted");
    expect(keyboardItem).not.toHaveAttribute("data-highlighted");
    expect(keyboardItem.querySelector("svg")).not.toBeNull();
    expect(wirelessItem.querySelector("svg")).toBeNull();
  });

  it("accepts the highlighted item with Enter and opens one empty row", async () => {
    const browser = userEvent.setup();
    renderPage();

    await acceptKeyboardWithEnter(browser);

    // The first row holds the product, one empty row follows it…
    expect(quantityInputs()[0]).toHaveValue(1);
    expect(screen.getByText("1 / 5")).toBeInTheDocument();
    expect(codeInputs()[0]).toHaveValue("1001");
    // …and the focus sits on the name of that new row.
    expect(nameInputs()[1]).toHaveValue("");
    expect(nameInputs()[1]).toHaveFocus();
    await waitFor(() => expect(listItems()).toHaveLength(0));
  });

  it("accepts the highlighted item with Tab and jumps to the quantity, no new row", async () => {
    const browser = userEvent.setup();
    const selectSpy = vi.spyOn(HTMLInputElement.prototype, "select");
    renderPage();

    await openSimilarityList(browser);
    await browser.keyboard("{ArrowDown}");
    await browser.tab();

    await waitFor(() => expect(nameInputs()[0]).toHaveValue("Keyboard"));
    // Tab accepts in place: the row count does not change…
    expect(rows()).toHaveLength(1);
    // …and the focus lands on the amount of that same row, fully selected.
    expect(quantityInputs()[0]).toHaveValue(1);
    expect(quantityInputs()[0]).toHaveFocus();
    expect(selectSpy.mock.instances).toContain(quantityInputs()[0]);
  });

  it("marks an edited product name as invalid and drops its check mark", async () => {
    const browser = userEvent.setup();
    renderPage();

    await acceptKeyboardWithEnter(browser);

    // Delete a letter of the bound name: the row stops matching the product.
    await browser.click(nameInputs()[0]);
    await browser.keyboard("{Backspace}");
    await waitFor(() => expect(nameInputs()[0]).toHaveValue("Keyboar"));

    expect(nameInputs()[0]).toHaveAttribute("aria-invalid", "true");
    // The list item is no longer preselected: no check mark, no selection.
    const keyboardItem = itemNamed("Keyboard");
    expect(keyboardItem).not.toHaveAttribute("data-selected");
    expect(keyboardItem.querySelector("svg")).toBeNull();
    // Editing the name never creates a row by itself.
    expect(rows()).toHaveLength(2);
  });

  it("does not pile up empty rows when the edited name is accepted again", async () => {
    const browser = userEvent.setup();
    renderPage();

    await acceptKeyboardWithEnter(browser);

    // Edit the name of the row that holds the product…
    await browser.click(nameInputs()[0]);
    await browser.keyboard("{Backspace}");
    await waitFor(() => expect(nameInputs()[0]).toHaveValue("Keyboar"));
    expect(nameInputs()[0]).toHaveAttribute("aria-invalid", "true");
    expect(itemNamed("Keyboard")?.querySelector("svg")).toBeNull();

    // …and accept the same product from the similarity list again.
    await browser.keyboard("{ArrowDown}{Enter}");
    await waitFor(() => expect(nameInputs()[0]).toHaveValue("Keyboard"));

    // The empty row that already existed is reused instead of a second one.
    expect(rows()).toHaveLength(2);
    expect(nameInputs()[0]).not.toHaveAttribute("aria-invalid");
    expect(nameInputs()[1]).toHaveValue("");
    expect(nameInputs()[1]).toHaveFocus();
  });

  it("bumps the quantity when the same product is chosen again", async () => {
    const browser = userEvent.setup();
    renderPage();

    await acceptKeyboardWithEnter(browser);

    // Pick Keyboard once more from the empty row below.
    await browser.click(nameInputs()[1]);
    await browser.keyboard("K");
    await waitFor(() => expect(listItems()).toHaveLength(3));
    await browser.keyboard("{ArrowDown}{Enter}");
    await waitFor(() => expect(quantityInputs()[0]).toHaveValue(2));

    // No new row and no focus change: only the quantity went up.
    expect(rows()).toHaveLength(2);
    expect(quantityInputs()[1].value).toBe("");
    expect(nameInputs()[1]).toHaveFocus();
    expect(screen.getByText("2 / 5")).toBeInTheDocument();
  });

  it("bumps the quantity when the same code is typed again", async () => {
    const browser = userEvent.setup();
    renderPage();

    await browser.click(codeInputs()[0]);
    await browser.keyboard("1001{Enter}");
    await waitFor(() => expect(rows()).toHaveLength(2));

    await browser.click(codeInputs()[1]);
    await browser.keyboard("1001{Enter}");
    await waitFor(() => expect(quantityInputs()[0]).toHaveValue(2));

    expect(rows()).toHaveLength(2);
    // The focus stays where the code was typed and the row is emptied.
    expect(codeInputs()[1]).toHaveFocus();
    expect(codeInputs()[1]).toHaveValue("");
    expect(quantityInputs()[1].value).toBe("");
  });
});
