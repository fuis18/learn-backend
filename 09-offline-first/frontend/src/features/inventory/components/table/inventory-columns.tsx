import { createColumnHelper } from "@tanstack/react-table";
import type { Inventory } from "../../types/inventory.types";
import type { DataTableFeatures } from "./inventory-features";
import InventoryDialog from "../InventoryDialog";
import StockDialog from "../StockDialog";
import DeleteRow from "./DeleteRow";

const columnHelper = createColumnHelper<DataTableFeatures, Inventory>();

// The inventory page shows what the pantry holds: the stock name, the
// ingredient and the accumulated quantity in the ingredient's own unit.
// Purchase presentations live with the suppliers (admin), and the + Stock
// action is where new stock enters: the quote ranks the presentations for
// the typed quantity and the selected supplier (or Custom, no supplier)
// decides what is added.
export const inventoryColumns = columnHelper.columns([
  columnHelper.accessor("name", {
    header: "Name",
  }),
  columnHelper.display({
    id: "ingredient",
    header: "Ingredient",
    cell: (info) => info.row.original.ingredient.name,
  }),
  columnHelper.display({
    id: "quantity",
    header: "Quantity / unit",
    cell: (info) => {
      const item = info.row.original;
      return `${item.quantity} ${item.unit.abbreviation}`;
    },
  }),
  columnHelper.display({
    id: "actions",
    header: "Action",
    cell: (info) => (
      <div className="flex gap-2">
        <StockDialog inventory={info.row.original} />
        <InventoryDialog inventory={info.row.original} />
        <DeleteRow inventory={info.row.original} />
      </div>
    ),
  }),
]);
