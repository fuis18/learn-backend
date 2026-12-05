import { Fragment, type MouseEvent } from "react";
import { ArrowDown, ArrowUp, ChevronsUpDown } from "lucide-react";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import PagTable from "@/components/PaginationTable";
import ErrorState from "@/components/ErrorState";
import { getErrorMessage } from "@/lib/errors";
import type { Supplier } from "../types/suppliers.types";
import useSuppliersTable from "./table/useSuppliersTable";
import type { Presentation } from "@/features/presentations/types/presentations.types";
import PresentationsTable from "@/features/presentations/components/PresentationsTable";
import PresentationDialog from "@/features/presentations/components/PresentationDialog";

interface SuppliersTableProps {
  data: Supplier[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
  /** The offers catalog; each expanded row shows its supplier's slice. */
  presentations?: Presentation[];
  presentationsLoading?: boolean;
  presentationsFetching?: boolean;
  presentationsError?: Error | null;
  onPresentationsRetry?: () => void;
}

const SuppliersTable = ({
  data,
  isLoading,
  isFetching,
  error,
  onRetry,
  presentations = [],
  presentationsLoading,
  presentationsFetching,
  presentationsError,
  onPresentationsRetry,
}: SuppliersTableProps) => {
  const table = useSuppliersTable(data);
  const rows = table.getRowModel().rows;

  // Clicking anywhere on the row toggles the presentations panel, except
  // on the row's own action buttons (View / Edit / Delete), which must
  // keep their own behavior.
  const rowClickToggles =
    (toggle: (event: MouseEvent) => void) => (event: MouseEvent) => {
      const target = event.target;
      if (
        target instanceof Element &&
        target.closest("button, a, input, select, textarea")
      ) {
        return;
      }
      toggle(event);
    };

  return (
    <div>
      <Table className="suppliers-table">
        <TableHeader>
          {table.getHeaderGroups().map((headerGroup) => (
            <TableRow key={headerGroup.id}>
              {headerGroup.headers.map((header) => {
                const isSorted = header.column.getIsSorted();

                return (
                  <TableHead
                    key={header.id}
                    onClick={header.column.getToggleSortingHandler()}
                    className={
                      header.column.getCanSort()
                        ? "cursor-pointer select-none"
                        : undefined
                    }
                  >
                    <span className="inline-flex items-center gap-1">
                      {header.isPlaceholder ? null : (
                        <table.FlexRender header={header} />
                      )}
                      {header.column.getCanSort() &&
                        (isSorted === "asc" ? (
                          <ArrowUp className="h-3 w-3" />
                        ) : isSorted === "desc" ? (
                          <ArrowDown className="h-3 w-3" />
                        ) : (
                          <ChevronsUpDown className="h-3 w-3 opacity-50" />
                        ))}
                    </span>
                  </TableHead>
                );
              })}
            </TableRow>
          ))}
        </TableHeader>

        <TableBody>
          {isLoading ? (
            <TableRow>
              <TableCell
                colSpan={table.getAllLeafColumns().length}
                className="h-24 text-center text-muted-foreground"
              >
                Loading suppliers…
              </TableCell>
            </TableRow>
          ) : error ? (
            <TableRow>
              <TableCell
                colSpan={table.getAllLeafColumns().length}
                className="h-24"
              >
                <ErrorState
                  variant="inline"
                  title="Couldn't load suppliers"
                  description={getErrorMessage(
                    error,
                    "Error loading suppliers",
                  )}
                  onRetry={onRetry}
                  retrying={isFetching}
                />
              </TableCell>
            </TableRow>
          ) : rows.length ? (
            rows.map((row) => (
              <Fragment key={row.id}>
                <TableRow
                  onClick={rowClickToggles(row.getToggleExpandedHandler())}
                  className="cursor-pointer"
                >
                  {row.getAllCells().map((cell) => (
                    <TableCell key={cell.id}>
                      <table.FlexRender cell={cell} />
                    </TableCell>
                  ))}
                </TableRow>

                {row.getIsExpanded() && (
                  <TableRow
                    className="cursor-default hover:bg-transparent"
                    data-testid="supplier-presentations-row"
                  >
                    <TableCell
                      colSpan={table.getAllLeafColumns().length}
                      className="whitespace-normal p-0"
                    >
                      <div
                        id={`supplier-presentations-${row.id}`}
                        className="px-4 py-3 animate-in fade-in-0 duration-200"
                      >
                        <PresentationsTable
                          data={presentations.filter(
                            (item) => item.supplierId === Number(row.id),
                          )}
                          isLoading={presentationsLoading}
                          isFetching={presentationsFetching}
                          error={presentationsError}
                          onRetry={onPresentationsRetry}
                        />
                        <PresentationDialog
                          fullWidth
                          defaultSupplierId={Number(row.id)}
                        />
                      </div>
                    </TableCell>
                  </TableRow>
                )}
              </Fragment>
            ))
          ) : (
            <TableRow>
              <TableCell
                colSpan={table.getAllLeafColumns().length}
                className="h-24 text-center text-muted-foreground"
              >
                No suppliers yet — create the first one.
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>

      {!isLoading && !error && (
        <PagTable
          page={table.state.pagination.pageIndex + 1}
          setPage={(page) => table.setPageIndex(page - 1)}
          totalPages={table.getPageCount()}
        />
      )}
    </div>
  );
};

export default SuppliersTable;
