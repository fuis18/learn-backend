import { createColumnHelper } from "@tanstack/react-table";
import type { Sale } from "@/features/sales/types/sales.types";
import type { SalesFeatures } from "./sales-features";
import { Button } from "@/components/ui/button";
import { ArrowUpDown, Flag } from "lucide-react";
import { CURRENCY_FORMATTERS } from "@/config";
import { toPeruDay, toPeruTime } from "@/lib/date";

const columnHelper = createColumnHelper<SalesFeatures, Sale>();

const totalFormatter = CURRENCY_FORMATTERS.USD;

interface SalesColumnOptions {
  onReport: (saleId: number) => void;
  reportedSaleIds?: Set<number>;
}

export function getSalesColumns({
  onReport,
  reportedSaleIds,
}: SalesColumnOptions) {
  return columnHelper.columns([
    columnHelper.accessor("id", {
      header: "ID",
    }),
    columnHelper.display({
      id: "day",
      header: "Day",
      cell: (info) => <span>{toPeruDay(info.row.original.date)}</span>,
    }),
    columnHelper.accessor("date", {
      header: ({ column }) => (
        <Button
          variant="ghost"
          onClick={() => column.toggleSorting(column.getIsSorted() === "asc")}
        >
          Hour
          <ArrowUpDown className="ml-2 h-4 w-4" />
        </Button>
      ),
      cell: (info) => toPeruTime(info.getValue()),
      sortFn: "datetime",
    }),
    columnHelper.accessor("total", {
      header: "Total",
      cell: (info) => totalFormatter.format(info.getValue()),
    }),
    columnHelper.display({
      id: "reportAction",
      header: "Report",
      cell: (info) => {
        const isReported = reportedSaleIds?.has(info.row.original.id);
        return (
          <Button
            variant="ghost"
            size="sm"
            className="h-min"
            disabled={isReported}
            onClick={(e) => {
              e.stopPropagation();
              onReport(info.row.original.id);
            }}
            title="Report sale"
          >
            <Flag
              className={
                isReported ? "text-muted-foreground" : "text-destructive"
              }
            />
          </Button>
        );
      },
    }),
  ]);
}
