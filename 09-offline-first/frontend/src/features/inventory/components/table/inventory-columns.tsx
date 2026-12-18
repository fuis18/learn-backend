import { createColumnHelper } from "@tanstack/react-table";
import type { Inventory, InventoryVariant } from "../../types/inventory.types";
import type { DataTableFeatures } from "./inventory-features";
import InventoryDialog from "../InventoryDialog";
import DeleteRow from "./DeleteRow";
import { CURRENCY_FORMATTERS } from "@/config";

const columnHelper = createColumnHelper<DataTableFeatures, Inventory>();

const priceFormatter = CURRENCY_FORMATTERS.USD;

const pricePerBaseFormatter = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
  minimumFractionDigits: 2,
  maximumFractionDigits: 6,
});

const priceColumn = columnHelper.accessor("price", {
  header: "Price",
  cell: (info) => priceFormatter.format(info.getValue()),
});

const pricePerBaseUnitColumn = columnHelper.display({
  id: "price-per-base-unit",
  header: "Per base unit",
  cell: (info) => {
    const item = info.row.original;
    const perBaseUnit =
      item.price / (item.packageQuantity * item.unit.baseMultiplier);
    return pricePerBaseFormatter.format(perBaseUnit);
  },
});

const actionsColumn = columnHelper.display({
  id: "actions",
  header: "Action",
  cell: (info) => (
    <div className="flex gap-2">
      <InventoryDialog inventory={info.row.original} />
      <DeleteRow inventory={info.row.original} />
    </div>
  ),
});

const packageColumn = columnHelper.display({
  id: "package",
  header: "Package",
  cell: (info) => {
    const item = info.row.original;
    return `${item.packageQuantity} ${item.unit.abbreviation}`;
  },
});

const supplierColumn = columnHelper.display({
  id: "supplier",
  header: "Supplier",
  cell: (info) => info.row.original.supplier.name,
});

const ingredientColumn = columnHelper.display({
  id: "ingredient",
  header: "Ingredient",
  cell: (info) => info.row.original.ingredient.name,
});

export const getInventoryColumns = (variant: InventoryVariant) =>
  variant === "supplier"
    ? columnHelper.columns([
        ingredientColumn,
        packageColumn,
        priceColumn,
        pricePerBaseUnitColumn,
        actionsColumn,
      ])
    : columnHelper.columns([
        supplierColumn,
        packageColumn,
        priceColumn,
        pricePerBaseUnitColumn,
        actionsColumn,
      ]);
