import { createColumnHelper } from "@tanstack/react-table";
import { ArrowUpDown } from "lucide-react";
import { Button } from "@/components/ui/button";
import { CURRENCY_FORMATTERS } from "@/config";
import { toPeruDay, toPeruTime } from "@/lib/date";
import { ReportActionsMenu } from "../ReportActionsMenu";
import { ReportStatusPill } from "../ReportStatusPill";
import type { SaleReportItem } from "../../types/sale-reports.types";
import type { SaleReportFeatures } from "./sale-report-features";

const columnHelper = createColumnHelper<SaleReportFeatures, SaleReportItem>();

const totalFormatter = CURRENCY_FORMATTERS.USD;

export const saleReportColumns = columnHelper.columns([
  columnHelper.accessor("saleId", {
    header: "ID",
    sortFn: "alphanumeric",
  }),
  columnHelper.accessor("date", {
    header: ({ column }) => (
      <Button
        variant="ghost"
        onClick={() => column.toggleSorting(column.getIsSorted() === "asc")}
      >
        Date & hour
        <ArrowUpDown className="ml-2 h-4 w-4" />
      </Button>
    ),
    cell: (info) => (
      <span>
        {toPeruDay(info.getValue())} {toPeruTime(info.getValue())}
      </span>
    ),
    sortFn: "datetime",
  }),
  columnHelper.accessor("total", {
    header: ({ column }) => (
      <Button
        variant="ghost"
        onClick={() => column.toggleSorting(column.getIsSorted() === "asc")}
      >
        Total
        <ArrowUpDown className="ml-2 h-4 w-4" />
      </Button>
    ),
    cell: (info) => totalFormatter.format(info.getValue()),
    sortFn: "alphanumeric",
  }),
  columnHelper.accessor("status", {
    header: "Status",
    cell: (info) => <ReportStatusPill status={info.getValue()} />,
    sortFn: "alphanumeric",
  }),
  columnHelper.display({
    id: "actions",
    header: "Actions",
    cell: (info) => <ReportActionsMenu report={info.row.original} />,
  }),
]);
