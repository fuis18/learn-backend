import { useTable } from "@tanstack/react-table";
import type { SaleItem } from "@/features/sales/types/sales.types";
import { features } from "./sale-dialog-features";
import { saleDialogColumns } from "./sale-dialog-columns";

/** The sale-details table: a fixed list of lines with nothing to sort,
 *  page or select, so it keeps no state of its own. */
const useSaleDialogTable = (data: SaleItem[]) =>
  useTable({
    features,
    columns: saleDialogColumns,
    data,
    getRowId: (row) => String(row.id),
  });

export default useSaleDialogTable;
