import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Quote } from "@/features/inventory";
import StockQuoteSection, {
  CUSTOM_SUPPLIER,
  type SupplierChoice,
} from "./StockQuoteSection";
import * as inventoryApi from "../api/inventory.api";

vi.mock("../api/inventory.api", () => ({
  quoteInventory: vi.fn(),
}));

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

interface SectionProps {
  quantity: number;
  onSelectChange: (choice: SupplierChoice) => void;
}

const Section = ({ quantity, onSelectChange }: SectionProps) => (
  <StockQuoteSection
    ingredientId={1}
    quantity={quantity}
    unitId={2}
    onSelectChange={onSelectChange}
  />
);

const renderSection = (onSelectChange: (choice: SupplierChoice) => void) =>
  renderWithProviders(<Section quantity={1} onSelectChange={onSelectChange} />);

describe("StockQuoteSection", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(inventoryApi.quoteInventory).mockResolvedValue(quote);
  });

  it("quotes every offer with Custom preselected", async () => {
    const onSelectChange = vi.fn();
    renderSection(onSelectChange);

    expect(await screen.findByRole("radio", { name: "Custom" })).toBeChecked();
    expect(inventoryApi.quoteInventory).toHaveBeenCalledWith(1, 1, 2);

    // Both offers are compared, and the winner is not the picked row yet.
    expect(screen.getByRole("radio", { name: "Molino SA" })).not.toBeChecked();
    expect(
      screen.getByRole("radio", { name: "Distribuidora" }),
    ).not.toBeChecked();
    expect(screen.getByText("★ best")).toBeInTheDocument();
    expect(onSelectChange).toHaveBeenCalledWith(CUSTOM_SUPPLIER);
  });

  it("reports the picked supplier", async () => {
    const onSelectChange = vi.fn();
    renderSection(onSelectChange);

    const molino = await screen.findByRole("radio", { name: "Molino SA" });
    await userEvent.click(molino);

    expect(molino).toBeChecked();
    expect(screen.getByRole("radio", { name: "Custom" })).not.toBeChecked();
    expect(onSelectChange).toHaveBeenLastCalledWith({
      type: "supplier",
      candidate: quote.candidates[0],
    });
  });

  it("falls back to Custom when the quantity changes", async () => {
    const onSelectChange = vi.fn();
    const { rerender } = renderSection(onSelectChange);

    const molino = await screen.findByRole("radio", { name: "Molino SA" });
    await userEvent.click(molino);
    expect(molino).toBeChecked();

    // A different quantity invalidates the old quote: the selection falls
    // back to Custom while the new comparison loads...
    rerender(<Section quantity={2} onSelectChange={onSelectChange} />);
    expect(await screen.findByRole("radio", { name: "Custom" })).toBeChecked();

    // ...and the refetched table comes back with Custom preselected.
    expect(inventoryApi.quoteInventory).toHaveBeenLastCalledWith(1, 2, 2);
    expect(screen.getByRole("radio", { name: "Molino SA" })).not.toBeChecked();
    expect(onSelectChange).toHaveBeenLastCalledWith(CUSTOM_SUPPLIER);
  });
});
