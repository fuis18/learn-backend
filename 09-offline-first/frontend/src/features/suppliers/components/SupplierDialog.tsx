import { Button } from "@/components/ui/button";
import FormDialog from "@/components/FormDialog";
import SupplierForm from "./SupplierForm";
import type { Supplier } from "../types/suppliers.types";

interface SupplierDialogProps {
  supplier?: Supplier;
}

const SupplierDialog = ({ supplier }: SupplierDialogProps) => {
  const isEdit = !!supplier;

  return (
    <FormDialog
      title={isEdit ? "Edit supplier" : "Create supplier"}
      trigger={
        isEdit ? (
          <button
            type="button"
            className="text-success hover:text-success/80"
          >
            Edit
          </button>
        ) : (
          <Button type="button">Create supplier</Button>
        )
      }
    >
      <SupplierForm supplier={supplier} />
    </FormDialog>
  );
};

export default SupplierDialog;
