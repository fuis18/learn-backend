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
import InventoryTable from "@/features/inventory/components/InventoryTable";
import InventoryDialog from "@/features/inventory/components/InventoryDialog";
import AddStockDialog from "./AddStockDialog";
import type { IngredientsTableProps } from "../types/ingredients.types";
import useIngredientsTable from "./table/useIngredientsTable";

const IngredientsTable = ({
  data,
  isLoading,
  isFetching,
  error,
  onRetry,
  inventory = [],
  inventoryLoading,
  inventoryFetching,
  inventoryError,
  onInventoryRetry,
}: IngredientsTableProps) => {
  const table = useIngredientsTable(data);
  const rows = table.getRowModel().rows;

  // Clicking anywhere on the row toggles the offers panel, except on the
  // row's own action buttons (Edit / Delete), which must keep their own
  // behavior. The chevron in the stock cell has its own handler and bubbles
  // up as a button too, so it never double-toggles.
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
                  description={getErrorMessage(
                    error,
                    "Error loading ingredients",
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
                    data-testid="ingredient-offers-row"
                  >
                    <TableCell
                      colSpan={table.getAllLeafColumns().length}
                      className="whitespace-normal p-0"
                    >
                      <div
                        id={`ingredient-offers-${row.id}`}
                        className="px-4 py-3 animate-in fade-in-0 duration-200 flex flex-col gap-3"
                      >
                        <div className="grid grid-cols-[1fr_min-content] gap-4">
                          <InventoryTable
                            variant="ingredient"
                            data={inventory.filter(
                              (item) => item.ingredientId === Number(row.id),
                            )}
                            isLoading={inventoryLoading}
                            isFetching={inventoryFetching}
                            error={inventoryError}
                            onRetry={onInventoryRetry}
                          />
                          {/* The two actions of the panel: a new offer for
                              this ingredient (the form already knows which
                              one) and more stock of it. */}
                          <div className="flex flex-col gap-2">
                            <InventoryDialog
                              defaultIngredientId={Number(row.id)}
                              defaultIngredientName={row.original.name}
                            />
                            <AddStockDialog ingredient={row.original} />
                          </div>
                        </div>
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
