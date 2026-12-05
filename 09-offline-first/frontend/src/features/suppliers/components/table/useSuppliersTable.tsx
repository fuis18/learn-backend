import { useEffect } from "react";
import { useTable } from "@tanstack/react-table";
import { CONFIG } from "@/config";
import type { Supplier } from "../../types/suppliers.types";
import { features } from "./suppliers-features";
import { suppliersColumns } from "./suppliers-columns";

const useSuppliersTable = (data: Supplier[]) => {
  const table = useTable({
    features,
    columns: suppliersColumns,
    data,
    getRowId: (row) => String(row.id),
    // Every supplier row can expand to show its presentations, even
    // though suppliers have no sub-rows.
    getRowCanExpand: () => true,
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

export default useSuppliersTable;
