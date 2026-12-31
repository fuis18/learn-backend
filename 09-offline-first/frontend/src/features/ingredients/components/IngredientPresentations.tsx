import InventoryTable from "@/features/inventory/components/InventoryTable";
import InventoryDialog from "@/features/inventory/components/InventoryDialog";
import useIngredientInventory from "@/features/inventory/hooks/useIngredientInventory";
import AddStockDialog from "./AddStockDialog";
import type { Ingredient } from "../types/ingredients.types";

interface IngredientPresentationsProps {
  ingredient: Ingredient;
}

/** The accordion panel of one ingredient. It mounts only when the row opens,
 *  so the offers are fetched at that moment — the page itself loads nothing
 *  but the ingredients. */
const IngredientPresentations = ({
  ingredient,
}: IngredientPresentationsProps) => {
  const { inventory, isLoading, isFetching, error, refetch } =
    useIngredientInventory(ingredient.id);

  return (
    <div className="px-4 py-3 animate-in fade-in-0 duration-200 flex flex-col gap-3">
      <div className="grid grid-cols-[1fr_min-content] gap-4">
        <InventoryTable
          variant="ingredient"
          data={inventory}
          isLoading={isLoading}
          isFetching={isFetching}
          error={error}
          onRetry={() => void refetch()}
        />
        {/* The two actions of the panel: a new offer for this ingredient
            (the form already knows which one) and more stock of it. */}
        <div className="flex flex-col gap-2">
          <InventoryDialog
            defaultIngredientId={ingredient.id}
            defaultIngredientName={ingredient.name}
          />
          <AddStockDialog ingredient={ingredient} />
        </div>
      </div>
    </div>
  );
};

export default IngredientPresentations;
