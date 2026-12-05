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
import type { SaleReportsTableProps } from "../types/sale-reports.types";
import useSaleReportsTable from "./table/useSaleReportsTable";

/**
 * The admin review queue: one row per reported sale with its status and
 * action menu. Pending rows get a subtle amber tint so the work left to
 * review stands out.
 */
const SaleReportsTable = ({
  data,
  isLoading,
  isFetching,
  error,
  onRetry,
}: SaleReportsTableProps) => {
  const table = useSaleReportsTable(data);
  const rows = table.getRowModel().rows;
  const colSpan = table.getAllLeafColumns().length;

  return (
    <Table>
      <TableHeader>
        {table.getHeaderGroups().map((headerGroup) => (
          <TableRow key={headerGroup.id}>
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
              Loading reports…
            </TableCell>
          </TableRow>
        ) : error ? (
          <TableRow>
            <TableCell colSpan={colSpan} className="h-24">
              <ErrorState
                variant="inline"
                title="Couldn't load reports"
                description={getErrorMessage(
                  error,
                  "Error loading the reported sales",
                )}
                onRetry={onRetry}
                retrying={isFetching}
              />
            </TableCell>
          </TableRow>
        ) : rows.length ? (
          rows.map((row) => (
            <TableRow
              key={row.id}
              className={cn(
                row.original.status === "pending" &&
                  "bg-amber-500/5 hover:bg-amber-500/10",
              )}
            >
              {row.getAllCells().map((cell) => (
                <TableCell key={cell.id}>
                  <table.FlexRender cell={cell} />
                </TableCell>
              ))}
            </TableRow>
          ))
        ) : (
          <TableRow>
            <TableCell
              colSpan={colSpan}
              className="h-24 text-center text-muted-foreground"
            >
              No reported sales.
            </TableCell>
          </TableRow>
        )}
      </TableBody>
    </Table>
  );
};

export default SaleReportsTable;
