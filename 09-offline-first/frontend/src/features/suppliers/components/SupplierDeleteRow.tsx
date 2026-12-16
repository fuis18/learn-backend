import { useState } from "react";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { getErrorMessage } from "@/lib/errors";
import { useDeleteSupplier } from "../hooks/useSuppliers";
import type { Supplier } from "../types/suppliers.types";

interface SupplierDeleteRowProps {
  supplier: Supplier;
}

/** Deletes a supplier after an explicit confirmation (linked inventory
 * rows keep their data; the server nulls the link). */
const SupplierDeleteRow = ({ supplier }: SupplierDeleteRowProps) => {
  const deleteSupplier = useDeleteSupplier();
  const { alert, show, hide } = useAlert();
  const [confirmOpen, setConfirmOpen] = useState(false);

  const handleDelete = () => {
    deleteSupplier.mutate(supplier.id, {
      onSuccess: () => {
        setConfirmOpen(false);
        show({
          variant: "success",
          title: "Supplier removed",
          description: `"${supplier.name}" was successfully removed.`,
        });
      },
      onError: (error) => {
        setConfirmOpen(false);
        show({
          variant: "error",
          title: "Error while deleting",
          description: getErrorMessage(
            error,
            "The supplier could not be deleted",
          ),
        });
      },
    });
  };

  return (
    <>
      <button
        type="button"
        className="text-destructive hover:text-destructive/80"
        onClick={() => setConfirmOpen(true)}
      >
        Delete
      </button>

      <AlertDialog
        open={confirmOpen}
        onOpenChange={(next) => {
          if (!deleteSupplier.isPending) setConfirmOpen(next);
        }}
        variant="error"
        title="Delete supplier"
        description={`"${supplier.name}" will be removed. Its inventory offers are deleted with it (the affected recipes and products are recalculated).`}
        onConfirm={handleDelete}
        confirmLabel="Delete"
        loading={deleteSupplier.isPending}
      />

      <AlertDialog
        open={alert.open}
        onOpenChange={(next) => {
          if (!next) hide();
        }}
        variant={alert.variant}
        title={alert.title}
        description={alert.description}
      />
    </>
  );
};

export default SupplierDeleteRow;
