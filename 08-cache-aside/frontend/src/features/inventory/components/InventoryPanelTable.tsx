import {
  Table,
  TableBody,
  TableCell,
  TableRow,
} from "@/components/ui/table";
import PagTable from "@/components/PaginationTable";
import ErrorState from "@/components/ErrorState";
import { getErrorMessage } from "@/lib/errors";
import type { InventoryTableProps } from "../types/inventory.types";
import useInventoryPanelTable from "./table/useInventoryPanelTable";

/** Headerless presentations list — it renders inside the ingredient
 *  accordion panel, where a repeating table header and the ingredient
 *  column (every row shares it) would only add noise. */
const InventoryPanelTable = ({
  data,
  isLoading,
  isFetching,
  error,
  onRetry,
}: InventoryTableProps) => {
  const table = useInventoryPanelTable(data);
  const rows = table.getRowModel().rows;

  return (
    <div>
      <Table className="inventory-panel-table">
        <TableBody>
          {isLoading ? (
            <TableRow>
              <TableCell
                colSpan={table.getAllLeafColumns().length}
                className="h-24 text-center text-muted-foreground"
              >
                Loading presentations…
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
                  title="Couldn't load presentations"
                  description={getErrorMessage(
                    error,
                    "Error loading presentations",
                  )}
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
                No presentations yet — add the first one.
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

export default InventoryPanelTable;
