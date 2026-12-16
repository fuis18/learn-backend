import { useSuppliers } from "../hooks/useSuppliers";
import SuppliersTable from "./SuppliersTable";
import SuppliersOptions from "./SuppliersOptions";

/**
 * SuppliersPage is the admin suppliers view: the supplier catalog (view,
 * edit, delete) on the left with its create and import actions on the
 * right. Each supplier row expands into an accordion panel with the
 * inventory offers it sells — the packages (ingredient + size + price) the
 * quote and the recipe costs are built from.
 */
const SuppliersPage = () => {
  const { data, isLoading, isFetching, error, refetch } = useSuppliers();
  const suppliers = data ?? [];

  return (
    <main className="space-y-8">
      <section className="container-options">
        <SuppliersTable
          data={suppliers}
          isLoading={isLoading}
          isFetching={isFetching}
          error={error}
          onRetry={() => void refetch()}
        />
        <SuppliersOptions />
      </section>
    </main>
  );
};

export default SuppliersPage;
