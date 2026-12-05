import { useSuppliers } from "../hooks/useSuppliers";
import SuppliersTable from "./SuppliersTable";
import SupplierDialog from "./SupplierDialog";

/**
 * SuppliersPage is the admin suppliers view: the full table (view, edit,
 * delete) on the left and the create action on the right, laid out with
 * the same two-column grid as ProductsPage. The details view links each
 * supplier to its inventory presentations.
 */
const SuppliersPage = () => {
  const { data, isLoading, isFetching, error, refetch } = useSuppliers();
  const suppliers = data ?? [];

  return (
    <main className="container-options">
      <div>
        <SuppliersTable
          data={suppliers}
          isLoading={isLoading}
          isFetching={isFetching}
          error={error}
          onRetry={() => void refetch()}
        />
      </div>
      {/* h-fit keeps the trigger from stretching to the table's height
          (grid items align-self: stretch by default). */}
      <div className="h-fit">
        <SupplierDialog />
      </div>
    </main>
  );
};

export default SuppliersPage;
