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
import type { IngredientsTableProps } from "../types/ingredients.types";
import useIngredientsTable from "./table/useIngredientsTable";

const IngredientsTable = ({
  data,
  isLoading,
  isFetching,
  error,
  onRetry,
}: IngredientsTableProps) => {
  const table = useIngredientsTable(data);
  const rows = table.getRowModel().rows;

  return (
    <div>
      <Table className="ingredients-table">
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
                Loading ingredients…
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
                  title="Couldn't load ingredients"
                  description={getErrorMessage(error, "Error loading ingredients")}
                  onRetry={onRetry}
                  retrying={isFetching}
                />
              </TableCell>
            </TableRow>
          ) : rows.length ? (
            rows.map((row) => (
              <TableRow key={row.id}>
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
                colSpan={table.getAllLeafColumns().length}
                className="h-24 text-center text-muted-foreground"
              >
                No ingredients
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

export default IngredientsTable;
