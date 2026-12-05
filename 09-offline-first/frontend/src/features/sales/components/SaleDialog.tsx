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

interface SaleDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  saleItems: SaleItem[] | null;
  isLoading?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

const SaleDialog = ({
  open,
  onOpenChange,
  saleItems,
  isLoading = false,
  error = null,
  onRetry,
}: SaleDialogProps) => {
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
