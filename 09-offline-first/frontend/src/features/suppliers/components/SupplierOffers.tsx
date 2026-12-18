import { useInventory } from "@/features/inventory";
import InventoryTable from "@/features/inventory/components/InventoryTable";
import InventoryDialog from "@/features/inventory/components/InventoryDialog";

interface SupplierOffersProps {
  supplierId: number;
}

/**
 * The accordion panel of a supplier row: the offers of that supplier,
 * fetched with `GET /api/inventory?supplierId=<id>` (one query per expanded
 * row, cached under ["inventory", id]) plus the dialog to add another one.
 */
const SupplierOffers = ({ supplierId }: SupplierOffersProps) => {
  const { inventory, isLoading, isFetching, error, refetch } =
    useInventory(supplierId);

  return (
    <div className="grid grid-cols-[1fr_min-content] gap-4">
      <InventoryTable
        variant="supplier"
        data={inventory}
        isLoading={isLoading}
        isFetching={isFetching}
        error={error}
        onRetry={() => void refetch()}
      />
      <InventoryDialog defaultSupplierId={supplierId} />
    </div>
  );
};

export default SupplierOffers;
