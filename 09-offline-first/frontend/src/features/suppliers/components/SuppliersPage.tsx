import { useSuppliers } from "../hooks/useSuppliers";
import SuppliersTable from "./SuppliersTable";
import SupplierDialog from "./SupplierDialog";
import { usePresentations } from "@/features/presentations";

/**
 * SuppliersPage is the admin suppliers view: the supplier catalog (view,
 * edit, delete) on the left with its create action on the right. Each
 * supplier row expands into an accordion panel with the presentations it
 * sells — the packages (ingredient + size + price) the inventory quotes
 * and the recipe costs are built from.
 */
const SuppliersPage = () => {
  const { data, isLoading, isFetching, error, refetch } = useSuppliers();
  const suppliers = data ?? [];

  const {
    data: presentationsData,
    isLoading: presentationsLoading,
    isFetching: presentationsFetching,
    error: presentationsError,
    refetch: presentationsRefetch,
  } = usePresentations();
  const presentations = presentationsData ?? [];

  return (
    <main className="space-y-8">
      <section className="container-options">
        <div>
          <h2 className="mb-2 text-lg font-semibold">Suppliers</h2>
          <SuppliersTable
            data={suppliers}
            isLoading={isLoading}
            isFetching={isFetching}
            error={error}
            onRetry={() => void refetch()}
            presentations={presentations}
            presentationsLoading={presentationsLoading}
            presentationsFetching={presentationsFetching}
            presentationsError={presentationsError}
            onPresentationsRetry={() => void presentationsRefetch()}
          />
        </div>
        {/* h-fit keeps the trigger from stretching to the table's height
            (grid items align-self: stretch by default). */}
        <div className="h-fit">
          <SupplierDialog />
        </div>
      </section>
    </main>
  );
};

export default SuppliersPage;
