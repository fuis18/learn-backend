import { createColumnHelper } from "@tanstack/react-table";
import type { Inventory } from "../../types/inventory.types";
import type { DataTableFeatures } from "./inventory-features";
import InventoryDialog from "../InventoryDialog";
import DeleteRow from "./DeleteRow";
import { CURRENCY_FORMATTERS } from "@/config";

const columnHelper = createColumnHelper<DataTableFeatures, Inventory>();

const priceFormatter = CURRENCY_FORMATTERS.USD;

export const inventoryColumns = columnHelper.columns([
  columnHelper.accessor("name", {
    header: "Presentation",
  }),
  columnHelper.display({
    id: "ingredient",
    header: "Ingredient",
    cell: (info) => info.row.original.ingredient.name,
  }),
  columnHelper.display({
    id: "package",
    header: "Package",
    cell: (info) => {
      const item = info.row.original;
      return `${item.packageQuantity} ${item.unit.abbreviation}`;
    },
  }),
  columnHelper.display({
    id: "supplier",
    header: "Supplier",
    cell: (info) => info.row.original.supplier?.name ?? "—",
  }),
  columnHelper.accessor("price", {
    header: "Package price",
    cell: (info) => priceFormatter.format(info.getValue()),
  }),
  columnHelper.accessor("stock", {
    header: "Packages",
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
