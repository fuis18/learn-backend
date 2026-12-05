import { ArrowDown, ArrowUp, ChevronsUpDown } from "lucide-react";
import { cn } from "cn";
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
import type { RecipesTableProps } from "../types/recipes.types";
import useRecipesTable from "./table/useRecipesTable";

const RecipesTable = ({
  data,
  selectedId,
  onSelect,
  onDelete,
  isLoading,
  error,
  onRetry,
}: RecipesTableProps) => {
  const table = useRecipesTable({ data, onDelete });
  const rows = table.getRowModel().rows;

  return (
    <div>
      <Table className="recipes-table">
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
                Loading recipes…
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
                  title="Couldn't load recipes"
                  description={getErrorMessage(error, "Error loading recipes")}
                  onRetry={onRetry}
                />
              </TableCell>
            </TableRow>
          ) : rows.length ? (
            rows.map((row) => {
              const isSelected = selectedId === row.original.id;

              return (
                <TableRow
                  key={row.id}
                  aria-selected={isSelected}
                  className={cn(
                    "cursor-pointer hover:bg-muted/60",
                    isSelected && "bg-muted hover:bg-muted",
                  )}
                  onClick={(event) => {
                    // Ignore clicks that come from portaled UI (dialogs) in
                    // this row; React bubbles them through the row as well.
                    if (
                      event.target instanceof Node &&
                      !event.currentTarget.contains(event.target)
                    ) {
                      return;
                    }

                    onSelect(row.original.id);
                  }}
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
                colSpan={table.getAllLeafColumns().length}
                className="h-24 text-center text-muted-foreground"
              >
                No recipes yet.
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>

      {data.length > 0 && (
        <PagTable
          page={table.state.pagination.pageIndex + 1}
          setPage={(page) => table.setPageIndex(page - 1)}
          totalPages={table.getPageCount()}
        />
      )}
    </div>
  );
};

export default RecipesTable;
