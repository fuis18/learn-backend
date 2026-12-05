import { useEffect, useMemo } from "react";
import { useTable } from "@tanstack/react-table";
import { CONFIG } from "@/config";
import type { Recipe } from "../../types/recipes.types";
import { features } from "./recipes-features";
import { getRecipesColumns } from "./recipes-columns";

interface UseRecipesTableParams {
  data: Recipe[];
  onDelete: (id: number) => void;
}

const useRecipesTable = ({ data, onDelete }: UseRecipesTableParams) => {
  const columns = useMemo(() => getRecipesColumns({ onDelete }), [onDelete]);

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

export default useRecipesTable;
