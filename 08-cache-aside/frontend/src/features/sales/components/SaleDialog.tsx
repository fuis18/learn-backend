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
        className="max-w-lg max-h-[80vh] flex flex-col min-w-min"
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
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Code</TableHead>
                  <TableHead>Product</TableHead>
                  <TableHead>Quantity</TableHead>
                  <TableHead>Price</TableHead>
                  <TableHead>Total</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {saleItems.map((item) => (
                  <TableRow key={item.id}>
                    <TableCell>{item.code}</TableCell>
                    <TableCell>{item.name}</TableCell>
                    <TableCell>{item.quantity}</TableCell>
                    <TableCell>
                      {CURRENCY_FORMATTERS.USD.format(item.price_at_sale)}
                    </TableCell>
                    <TableCell>
                      {CURRENCY_FORMATTERS.USD.format(
                        item.price_at_sale * item.quantity,
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>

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
