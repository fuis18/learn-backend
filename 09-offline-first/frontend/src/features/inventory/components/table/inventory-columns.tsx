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

// One offer row: the package size, what it costs, what that costs per base
// unit of the ingredient (the number the prices are ranked on) and the
// supplier that sells it. The name is derived by the API, so it is not an
// editable field here either.
export const inventoryColumns = columnHelper.columns([
  columnHelper.display({
    id: "package",
    header: "Package",
    cell: (info) => {
      const item = info.row.original;
      return `${item.packageQuantity} ${item.unit.abbreviation}`;
    },
  }),
  columnHelper.accessor("price", {
    header: "Price",
    cell: (info) => priceFormatter.format(info.getValue()),
  }),
  // The API does not expose the price per base unit of an offer, so compute
  // it the same way the ingredient_unit_prices view does: price / (package
  // quantity x how many base units one package unit is).
  columnHelper.display({
    id: "price-per-base-unit",
    header: "Per base unit",
    cell: (info) => {
      const item = info.row.original;
      const perBaseUnit =
        item.price / (item.packageQuantity * item.unit.baseMultiplier);
      return pricePerBaseFormatter.format(perBaseUnit);
    },
  }),
  columnHelper.display({
    id: "supplier",
    header: "Supplier",
    cell: (info) => info.row.original.supplier.name,
  }),
  columnHelper.display({
    id: "actions",
    header: "Action",
    cell: (info) => (
      <div className="flex gap-2">
        <InventoryDialog inventory={info.row.original} />
        <DeleteRow inventory={info.row.original} />
      </div>
    ),
  }),
]);
