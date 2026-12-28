import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import DetailsDialog from "@/components/DetailsDialog";
import ErrorState from "@/components/ErrorState";
import { getErrorMessage } from "@/lib/errors";
import { CURRENCY_FORMATTERS } from "@/config";
import type { SaleItem } from "@/features/sales/types/sales.types";
import useSaleDialogTable from "./table/useSaleDialogTable";
import { saleCellClass } from "./table/sale-dialog-columns";

interface SaleDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  saleItems: SaleItem[] | null;
  isLoading?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/** Stable empty list: the hook runs unconditionally, even while the sale
 *  is still loading (or failed to load) and there is nothing to show. */
const EMPTY_SALE_ITEMS: SaleItem[] = [];

const SaleDialog = ({
  open,
  onOpenChange,
  saleItems,
  isLoading = false,
  error = null,
  onRetry,
}: SaleDialogProps) => {
  const table = useSaleDialogTable(saleItems ?? EMPTY_SALE_ITEMS);
  const rows = table.getRowModel().rows;

  const totalSale =
    saleItems?.reduce(
      (sum, item) => sum + item.price_at_sale * item.quantity,
      0,
    ) ?? 0;

  return (
    <DetailsDialog
      open={open}
      onOpenChange={onOpenChange}
      title="Sale details"
      className="sm:max-w-lg max-h-[80vh] flex flex-col"
    >
        {error ? (
          <ErrorState
            variant="inline"
            title="Couldn't load the sale"
            description={getErrorMessage(
              error,
              "The sale details could not be loaded.",
            )}
            onRetry={onRetry}
          />
        ) : isLoading || !saleItems ? (
          <p className="text-muted-foreground">Loading...</p>
        ) : (
          <>
            <div className="flex-1 min-h-0 overflow-auto">
              <Table className="sales-dialog-table">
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
                  {rows.map((row) => (
                    <TableRow key={row.id}>
                      {row.getAllCells().map((cell) => (
                        <TableCell
                          key={cell.id}
                          className={saleCellClass(cell.column.id)}
                        >
                          <table.FlexRender cell={cell} />
                        </TableCell>
                      ))}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>

            <div className="flex justify-end items-center border-t pt-3">
              <span className="font-semibold">
                Total sale: {CURRENCY_FORMATTERS.USD.format(totalSale)}
              </span>
            </div>
          </>
        )}
      </DetailsDialog>
    );
  };

export default SaleDialog;
