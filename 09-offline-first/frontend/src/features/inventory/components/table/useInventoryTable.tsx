import { useEffect, useMemo } from "react";
import { useTable } from "@tanstack/react-table";
import { CONFIG } from "@/config";
import type { Inventory, InventoryVariant } from "../../types/inventory.types";
import { features } from "./inventory-features";
import { getInventoryColumns } from "./inventory-columns";

/** Table hook for the offers list that renders inside an accordion panel
 *  (ingredients and suppliers pages): no sorting UI, so the columns carry
 *  no sort handlers and the sorted row model never runs. The variant picks
 *  the columns of the page hosting the accordion. */
const useInventoryTable = (data: Inventory[], variant: InventoryVariant) => {
  const columns = useMemo(() => getInventoryColumns(variant), [variant]);

  const table = useTable({
    features,
    columns,
    data,
    getRowId: (row) => String(row.id),
    initialState: {
      pagination: {
        pageIndex: 0,
        pageSize: CONFIG.LIMIT,
      },
    },
  });

  // Keep the page index inside the valid range whenever the data shrinks.
  const pageCount = table.getPageCount();
  const pageIndex = table.state.pagination.pageIndex;

  useEffect(() => {
    if (pageCount === 0) {
      if (pageIndex !== 0) table.setPageIndex(0);
      return;
    }
    if (pageIndex > pageCount - 1) {
      table.setPageIndex(pageCount - 1);
    }
  }, [pageCount, pageIndex, table]);

  return table;
};

export default useInventoryTable;
