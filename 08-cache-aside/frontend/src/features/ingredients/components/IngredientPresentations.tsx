import InventoryTable from "@/features/inventory/components/InventoryTable";
import InventoryDialog from "@/features/inventory/components/InventoryDialog";
import useIngredientInventory from "@/features/inventory/hooks/useIngredientInventory";

interface IngredientPresentationsProps {
  ingredientId: number;
  ingredientName: string;
}

/** The accordion panel of one ingredient. It mounts only when the row opens,
 *  so the presentations are fetched at that moment — the page itself loads
 *  nothing but the ingredients. */
const IngredientPresentations = ({
  ingredientId,
  ingredientName,
}: IngredientPresentationsProps) => {
  const {
    inventory,
    isLoading,
    isFetching,
    error,
    refetch,
  } = useIngredientInventory(ingredientId);

  return (
    <div className="px-4 py-3 animate-in fade-in-0 duration-200 grid grid-cols-[1fr_min-content] gap-4">
      <InventoryTable
        data={inventory}
        isLoading={isLoading}
        isFetching={isFetching}
        error={error}
        onRetry={() => void refetch()}
      />
      <InventoryDialog
        defaultIngredientId={ingredientId}
        defaultIngredientName={ingredientName}
      />
    </div>
  );
};

export default IngredientPresentations;
