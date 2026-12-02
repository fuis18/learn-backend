import { cn } from "cn";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import ErrorState from "@/components/ErrorState";
import { getErrorMessage } from "@/lib/errors";
import type { SalesTableProps } from "@/features/sales/types/sales.types";
import useSalesTable from "./table/useSalesTable";

const SalesTable = ({
  data,
  isLoading,
  isFetching,
  error,
  onRetry,
  onRowClick,
  onReport,
  reportedSaleIds,
}: SalesTableProps) => {
  const table = useSalesTable({ data, onReport, reportedSaleIds });
  const rows = table.getRowModel().rows;
  const colSpan = table.getAllLeafColumns().length;

  return (
    <Table className="sales-table">
      <TableHeader>
        {table.getHeaderGroups().map((headerGroup) => (
          <TableRow key={headerGroup.id} className="SalesTable-row">
            {headerGroup.headers.map((header) => (
              <TableHead key={header.id}>
                {header.isPlaceholder ? null : (
                  <table.FlexRender header={header} />
                )}
              </TableHead>
            ))}
          </TableRow>
        ))}
      </TableHeader>

      <TableBody>
        {isLoading ? (
          <TableRow>
            <TableCell
              colSpan={colSpan}
              className="h-24 text-center text-muted-foreground"
            >
              Loading sales…
            </TableCell>
          </TableRow>
        ) : error ? (
          <TableRow>
            <TableCell colSpan={colSpan} className="h-24">
              <ErrorState
                variant="inline"
                title="Couldn't load sales"
                description={getErrorMessage(error, "Error loading sales")}
                onRetry={onRetry}
                retrying={isFetching}
              />
            </TableCell>
          </TableRow>
        ) : rows.length ? (
          rows.map((row) => {
            const isReported = reportedSaleIds?.has(row.original.id);
            return (
              <TableRow
                key={row.id}
                className={cn(
                  "SalesTable-row cursor-pointer hover:bg-muted",
                  isReported && "bg-destructive/10 hover:bg-destructive/20",
                )}
                onClick={() => onRowClick?.(row.original.id)}
              >
                {row.getAllCells().map((cell) => (
                  <TableCell key={cell.id}>
                    <table.FlexRender cell={cell} />
                  </TableCell>
                ))}
              </TableRow>
            );
          })
        ) : (
          <TableRow>
            <TableCell
              colSpan={colSpan}
              className="h-24 text-center text-muted-foreground"
            >
              No results.
            </TableCell>
          </TableRow>
        )}
      </TableBody>
    </Table>
  );
};

export default SalesTable;
