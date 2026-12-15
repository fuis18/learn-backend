import IngredientsTable from "./IngredientsTable";
import IngredientsOptions from "./IngredientsOptions";
import useIngredients from "../hooks/useIngredients";
import { useInventory } from "@/features/inventory";

const IngredientsPage = () => {
  const { ingredients, isLoading, isFetching, error, reloadAll, refetch } =
    useIngredients();
  const {
    inventory,
    isLoading: inventoryLoading,
    isFetching: inventoryFetching,
    error: inventoryError,
    refetch: inventoryRefetch,
  } = useInventory();

  return (
    <main className="container-options">
      <div>
        <IngredientsTable
          data={ingredients}
          isLoading={isLoading}
          isFetching={isFetching}
          error={error}
          onRetry={() => void refetch()}
          inventory={inventory}
          inventoryLoading={inventoryLoading}
          inventoryFetching={inventoryFetching}
          inventoryError={inventoryError}
          onInventoryRetry={() => void inventoryRefetch()}
        />
      </div>
      <IngredientsOptions
        data={ingredients}
        inventory={inventory}
        loadIngredients={reloadAll}
      />
    </main>
  );
};

export default IngredientsPage;
