import { useState } from "react";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import DetailsDialog from "@/components/DetailsDialog";
import ErrorState from "@/components/ErrorState";
import { getErrorMessage } from "@/lib/errors";
import ViewReportDialog from "./ViewReportDialog";
import { CURRENCY_FORMATTERS } from "@/config";
import type { SaleItem } from "@/features/sales/types/sales.types";
import useSaleDialogTable from "./table/useSaleDialogTable";
import { saleCellClass } from "./table/sale-dialog-columns";

interface SaleDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  saleItems: SaleItem[] | null;
  saleId: number | null;
  isReported: boolean;
  isLoading?: boolean;
  error?: Error | null;
  onRetry?: () => void;
  onSalesUpdated?: () => Promise<void> | void;
}

/** Stable empty list: the hook runs unconditionally, even while the sale
 *  is still loading (or failed to load) and there is nothing to show. */
const EMPTY_SALE_ITEMS: SaleItem[] = [];

const SaleDialog = ({
  open,
  onOpenChange,
  saleItems,
  saleId,
  isReported,
  isLoading = false,
  error = null,
  onRetry,
  onSalesUpdated,
}: SaleDialogProps) => {
  const [reportOpen, setReportOpen] = useState(false);

  const table = useSaleDialogTable(saleItems ?? EMPTY_SALE_ITEMS);
  const rows = table.getRowModel().rows;

  const totalSale =
    saleItems?.reduce(
      (sum, item) => sum + item.price_at_sale * item.quantity,
      0,
    ) ?? 0;

  const handleOpenChange = (next: boolean) => {
    // Closing the detail also closes the report stacked on top of it.
    if (!next) setReportOpen(false);
    onOpenChange(next);
  };

  return (
    <>
      <DetailsDialog
        open={open}
        onOpenChange={handleOpenChange}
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

            <div className="flex justify-between items-center border-t pt-3">
              {isReported && saleId !== null ? (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setReportOpen(true)}
                >
                  See report
                </Button>
              ) : (
                <span />
              )}
              <span className="font-semibold">
                Total sale: {CURRENCY_FORMATTERS.USD.format(totalSale)}
              </span>
            </div>
          </>
        )}
      </DetailsDialog>

      <ViewReportDialog
        open={reportOpen}
        onOpenChange={setReportOpen}
        saleId={saleId}
        onSalesUpdated={onSalesUpdated}
        onCloseParent={() => onOpenChange(false)}
      />
    </>
  );
};

export default SaleDialog;
