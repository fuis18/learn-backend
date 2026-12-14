import { createColumnHelper } from "@tanstack/react-table";
import type { Inventory } from "../../types/inventory.types";
import type { DataTableFeatures } from "./inventory-features";
import InventoryDialog from "../InventoryDialog";
import DeleteRow from "./DeleteRow";
import { CURRENCY_FORMATTERS } from "@/config";

const columnHelper = createColumnHelper<DataTableFeatures, Inventory>();

const priceFormatter = CURRENCY_FORMATTERS.USD;

// Price per base unit is usually a fraction of a dollar (for example
// $0.0016 per gram), so the regular 2-decimal currency format would hide
// the value. Show up to 6 decimals instead.
const pricePerBaseFormatter = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
  minimumFractionDigits: 2,
  maximumFractionDigits: 6,
});

// The table renders without a header (it lives inside the ingredient
// accordion panel, where every row belongs to the same ingredient), so the
// redundant ingredient column is gone and each cell speaks for itself.
export const inventoryPanelColumns = columnHelper.columns([
  columnHelper.display({
    id: "package",
    cell: (info) => {
      const item = info.row.original;
      return `${item.packageQuantity} ${item.unit.abbreviation}`;
    },
  }),
  columnHelper.accessor("price", {
    cell: (info) => priceFormatter.format(info.getValue()),
  }),
  // The API does not expose the price per base unit of a presentation, so
  // compute it the same way the ingredient_unit_prices view does:
  // price / (package quantity x how many base units one package unit is).
  columnHelper.display({
    id: "price-per-base-unit",
    cell: (info) => {
      const item = info.row.original;
      const perBaseUnit =
        item.price / (item.packageQuantity * item.unit.baseMultiplier);
      return pricePerBaseFormatter.format(perBaseUnit);
    },
  }),
  columnHelper.display({
    id: "actions",
    cell: (info) => (
      <div className="flex gap-2">
        <InventoryDialog inventory={info.row.original} />
        <DeleteRow inventory={info.row.original} />
      </div>
    ),
  }),
]);
