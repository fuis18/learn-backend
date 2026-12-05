import { createColumnHelper } from "@tanstack/react-table";
import type { Product } from "../../types/products.types";
import type { DataTableFeatures } from "./products-features";
import ProductDialog from "../ProductDialog";
import DeleteRow from "./DeleteRow";
import { CURRENCY_FORMATTERS } from "@/config";

const columnHelper = createColumnHelper<DataTableFeatures, Product>();

const priceFormatter = CURRENCY_FORMATTERS.USD;

export const productsColumns = columnHelper.columns([
  columnHelper.accessor("code", {
    header: "Code",
  }),
  columnHelper.accessor("name", {
    header: "Name",
  }),
  columnHelper.accessor("items", {
    header: "Items",
    cell: (info) => {
      const items = info.getValue() ?? [];
      if (items.length === 0) return "—";
      return items
        .map((item) =>
          item.lineType === "recipe"
            ? (item.recipeName ?? "Recipe")
            : (item.inventoryName ?? "Pack"),
        )
        .join(", ");
    },
  }),
  columnHelper.accessor("price", {
    header: "Price",
    cell: (info) => priceFormatter.format(info.getValue()),
  }),
  columnHelper.display({
    id: "actions",
    header: "Action",
    cell: (info) => (
      <div className="flex gap-2">
        <ProductDialog product={info.row.original} />
        <DeleteRow product={info.row.original} />
      </div>
    ),
  }),
]);
