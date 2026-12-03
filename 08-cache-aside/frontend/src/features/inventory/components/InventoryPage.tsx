import InventoryTable from "./InventoryTable";
import InventoryOptions from "./InventoryOptions";
import useInventory from "../hooks/useInventory";

const InventoryPage = () => {
  const { inventory, isLoading, isFetching, error, reloadAll, refetch } =
    useInventory();

  return (
    <main className="container-options">
      <div>
        <InventoryTable
          data={inventory}
          isLoading={isLoading}
          isFetching={isFetching}
          error={error}
          onRetry={() => void refetch()}
        />
      </div>
      <InventoryOptions data={inventory} loadInventory={reloadAll} />
    </main>
  );
};

export default InventoryPage;
