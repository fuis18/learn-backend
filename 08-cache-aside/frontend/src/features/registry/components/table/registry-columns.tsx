import type { Registry } from "@/features/registry/types/registry.types";
import type { DataTableFeatures } from "./registry-features";
import { CheckHeader, CheckCell } from "./cells/CheckRow";
import CodeCell from "./cells/CodeRow";
import QuantityCell from "./cells/QuantityRow";
import NameCell from "./cells/NameRow";
import { createColumnHelper } from "@tanstack/react-table";
import { CURRENCY_FORMATTERS } from "@/config";

const columnHelper = createColumnHelper<DataTableFeatures, Registry>();

const totalFormatter = CURRENCY_FORMATTERS.USD;

export const registryColumns = columnHelper.columns([
  columnHelper.accessor("id", {
    header: CheckHeader,
    cell: CheckCell,
    enableHiding: false,
  }),
  columnHelper.accessor("code", {
    header: "Code",
    cell: CodeCell,
  }),
  columnHelper.accessor("quantity", {
    header: "Quantity",
    cell: QuantityCell,
  }),
  columnHelper.accessor("name", {
    header: "Name",
    cell: NameCell,
  }),
  columnHelper.accessor("price", {
    header: "Price",
  }),
  columnHelper.accessor("total", {
    header: "Total",
    cell: (info) => (
      <span className="font-semibold">
        {totalFormatter.format(info.getValue())}
      </span>
    ),
  }),
]);
