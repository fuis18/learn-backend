import { createColumnHelper } from "@tanstack/react-table";
import { CURRENCY_FORMATTERS } from "@/config";
import type { SaleItem } from "@/features/sales/types/sales.types";
import type { SaleDialogFeatures } from "./sale-dialog-features";

const columnHelper = createColumnHelper<SaleDialogFeatures, SaleItem>();

const priceFormatter = CURRENCY_FORMATTERS.USD;

// TanStack column defs carry no className, so the component asks for the
// class of each column instead: long product names wrap instead of
// stretching the dialog's grid.
const CELL_CLASSES: Record<string, string> = {
  name: "whitespace-normal wrap-anywhere",
};

/** Class for the <TableCell> of a column, or undefined for the default. */
export const saleCellClass = (columnId: string): string | undefined =>
  CELL_CLASSES[columnId];

// One line of the sale: what was bought (the code and the product name are
// joined by the API and optional on the payload), how many units, what each
// cost and what the line adds up to. The list never sorts or pages, so the
// columns are a plain module-level constant.
export const saleDialogColumns = columnHelper.columns([
  columnHelper.accessor("code", {
    header: "Code",
    cell: (info) => info.getValue() ?? "",
  }),
  columnHelper.accessor("name", {
    header: "Product",
    cell: (info) => info.getValue() ?? "",
  }),
  columnHelper.accessor("quantity", {
    header: "Quantity",
  }),
  columnHelper.accessor("price_at_sale", {
    header: "Price",
    cell: (info) => priceFormatter.format(info.getValue()),
  }),
  columnHelper.display({
    id: "total",
    header: "Total",
    cell: (info) => {
      const item = info.row.original;
      return priceFormatter.format(item.price_at_sale * item.quantity);
    },
  }),
]);
