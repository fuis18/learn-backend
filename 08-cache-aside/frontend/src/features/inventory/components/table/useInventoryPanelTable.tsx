import { useEffect } from "react";
import { useTable } from "@tanstack/react-table";
import { CONFIG } from "@/config";
import type { Inventory } from "../../types/inventory.types";
import { features } from "./inventory-features";
import { inventoryPanelColumns } from "./inventory-panel-columns";

/** Table hook for the headerless presentations list that renders inside
 *  the ingredient accordion panel (no sorting UI, so the columns carry no
 *  headers and the sorted row model never runs). */
const useInventoryPanelTable = (data: Inventory[]) => {
  const table = useTable({
    features,
    columns: inventoryPanelColumns,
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

export default useInventoryPanelTable;
