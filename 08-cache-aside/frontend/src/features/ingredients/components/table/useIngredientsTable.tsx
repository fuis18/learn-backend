import { useEffect } from "react";
import { useTable } from "@tanstack/react-table";
import { CONFIG } from "@/config";
import type { Ingredient } from "../../types/ingredients.types";
import { features } from "./ingredient-features";
import { ingredientColumns } from "./ingredient-columns";

const useIngredientsTable = (data: Ingredient[]) => {
  const table = useTable({
    features,
    columns: ingredientColumns,
    data,
    getRowId: (row) => String(row.id),
    // Every ingredient row can expand to show its presentations, even
    // though ingredients have no sub-rows.
    getRowCanExpand: () => true,
    initialState: {
      pagination: {
        pageIndex: 0,
        pageSize: CONFIG.LIMIT,
      },
    },
  });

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

export default useIngredientsTable;
