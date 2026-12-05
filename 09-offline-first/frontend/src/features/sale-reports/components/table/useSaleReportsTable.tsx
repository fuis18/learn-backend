import { useTable } from "@tanstack/react-table";
import type { SaleReportItem } from "../../types/sale-reports.types";
import { features } from "./sale-report-features";
import { saleReportColumns } from "./sale-report-columns";

/** Review queue table: sorting only, no pagination (one row per
 * reported sale, newest report first). */
const useSaleReportsTable = (data: SaleReportItem[]) =>
  useTable({
    features,
    columns: saleReportColumns,
    data,
    getRowId: (row) => String(row.saleId),
  });

export default useSaleReportsTable;
