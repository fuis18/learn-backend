import { useMemo } from "react";
import { useTable } from "@tanstack/react-table";
import type { Sale } from "../../types/sales.types";
import { features } from "./sales-features";
import { getSalesColumns } from "./sales-columns";

interface UseSalesTableParams {
  data: Sale[];
  onReport: (saleId: number) => void;
  reportedSaleIds?: Set<number>;
}

const useSalesTable = ({
  data,
  onReport,
  reportedSaleIds,
}: UseSalesTableParams) => {
  const columns = useMemo(
    () => getSalesColumns({ onReport, reportedSaleIds }),
    [onReport, reportedSaleIds],
  );

  return useTable({
    features,
    columns,
    data,
    getRowId: (row) => String(row.id),
  });
};

export default useSalesTable;
