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

const listItems = () =>
  Array.from(
    document.querySelectorAll('[data-slot="combobox-item"]'),
  ) as HTMLElement[];

// Picks the Keyboard through its code: the row gets one unit and an empty
// row is appended after it (which the focus jumps to).
const acceptKeyboard = async (
  browser: ReturnType<typeof userEvent.setup>,
) => {
  await browser.click(codeInputs()[0]);
  await browser.keyboard("1001{Enter}");
  await waitFor(() => expect(quantityInputs()[0]).toHaveValue(1));
};

describe("QuantityRow", () => {
  it("selects the whole amount when the focus reaches it with Tab", async () => {
    const browser = userEvent.setup();
    const selectSpy = vi.spyOn(HTMLInputElement.prototype, "select");
    renderPage();

    await acceptKeyboard(browser);

    // The name column comes before the quantity: tabbing forward from the
    // name of the first row reaches its amount (the combobox's own
    // toggle button is one stop in between).
    await browser.click(nameInputs()[0]);
    await browser.tab();
    await browser.tab();

    expect(quantityInputs()[0]).toHaveFocus();
    expect(quantityInputs()[0]).toHaveValue(1);
    // The digits arrive fully selected, ready to be typed over.
    expect(selectSpy.mock.instances).toContain(quantityInputs()[0]);
  });

  it("keeps the native cursor placement when the amount is clicked", async () => {
    const browser = userEvent.setup();
    const selectSpy = vi.spyOn(HTMLInputElement.prototype, "select");
    renderPage();

    await acceptKeyboard(browser);
    // The focus system selected the name while jumping to the new row.
    selectSpy.mockClear();

    await browser.click(quantityInputs()[0]);

    expect(quantityInputs()[0]).toHaveFocus();
    // A click must not sweep the digits: the browser puts the cursor where
    // the pointer landed.
    expect(selectSpy).not.toHaveBeenCalled();
  });

  it("steps the amount with the arrow keys and never goes below zero", async () => {
    const browser = userEvent.setup();
    renderPage();

    await acceptKeyboard(browser);
    await browser.click(quantityInputs()[0]);

    await browser.keyboard("{ArrowUp}");
    expect(quantityInputs()[0]).toHaveValue(2);
    expect(screen.getByText("2 / 5")).toBeInTheDocument();

    await browser.keyboard("{ArrowDown}");
    expect(quantityInputs()[0]).toHaveValue(1);

    // One unit below that the cell is empty — never "0".
    await browser.keyboard("{ArrowDown}");
    expect(quantityInputs()[0].value).toBe("");

    // And it stays there.
    await browser.keyboard("{ArrowDown}");
    expect(quantityInputs()[0].value).toBe("");

    await browser.keyboard("{ArrowUp}");
    expect(quantityInputs()[0]).toHaveValue(1);
  });

  it("keeps an emptied amount empty instead of forcing it to 0", async () => {
    const browser = userEvent.setup();
    renderPage();

    await acceptKeyboard(browser);
    await browser.click(quantityInputs()[0]);
    await browser.keyboard("{Control>}a{/Control}{Backspace}");

    expect(quantityInputs()[0].value).toBe("");
    expect(quantityInputs()[0]).toHaveValue(null); // "" is not 0
  });

  it("paints the border red on Enter with an empty amount", async () => {
    const browser = userEvent.setup();
    renderPage();

    await acceptKeyboard(browser);
    await browser.click(quantityInputs()[0]);
    await browser.keyboard("{Control>}a{/Control}{Backspace}");
    expect(quantityInputs()[0].value).toBe("");

    // Nothing is red while the cell is simply empty…
    expect(quantityInputs()[0]).not.toHaveAttribute("aria-invalid");

    await browser.keyboard("{Enter}");
    // …Enter is the verification step.
    expect(quantityInputs()[0]).toHaveAttribute("aria-invalid", "true");
    // Enter on a row that already has an empty row below just focuses it.
    expect(rows()).toHaveLength(2);
    expect(nameInputs()[1]).toHaveFocus();
  });

  it("paints the border red on Enter when the amount exceeds the stock", async () => {
    const browser = userEvent.setup();
    renderPage();

    await acceptKeyboard(browser);
    await browser.click(quantityInputs()[0]);

    // Stock is 5: step up to 6 units.
    for (let unit = 1; unit < 6; unit += 1) {
      await browser.keyboard("{ArrowUp}");
    }
    expect(quantityInputs()[0]).toHaveValue(6);
    expect(screen.getByText("6 / 5")).toBeInTheDocument();
    expect(quantityInputs()[0]).not.toHaveAttribute("aria-invalid");

    await browser.keyboard("{Enter}");
    expect(quantityInputs()[0]).toHaveAttribute("aria-invalid", "true");
  });

  it("focuses the empty row below on Enter instead of stacking rows", async () => {
    const browser = userEvent.setup();
    renderPage();

    await acceptKeyboard(browser);
    expect(rows()).toHaveLength(2);

    // Enter on the row that holds the product reuses the empty row.
    await browser.click(quantityInputs()[0]);
    await browser.keyboard("{Enter}");
    expect(rows()).toHaveLength(2);
    expect(nameInputs()[1]).toHaveFocus();

    // Enter on the empty row itself does not add another one either.
    await browser.click(quantityInputs()[1]);
    await browser.keyboard("{Enter}");
    expect(rows()).toHaveLength(2);
    expect(nameInputs()[1]).toHaveFocus();
  });

  it("creates the next row on Enter when no empty row exists", async () => {
    const browser = userEvent.setup();
    renderPage();

    // Tab accepts the product in place, so no empty row follows it.
    await browser.click(nameInputs()[0]);
    await browser.keyboard("K");
    await waitFor(() => expect(listItems()).toHaveLength(2));
    await browser.keyboard("{ArrowDown}{Tab}");
    await waitFor(() => expect(rows()).toHaveLength(1));
    expect(quantityInputs()[0]).toHaveFocus();

    await browser.keyboard("{Enter}");
    await waitFor(() => expect(rows()).toHaveLength(2));
    expect(nameInputs()[1]).toHaveValue("");
    expect(nameInputs()[1]).toHaveFocus();
  });
});
