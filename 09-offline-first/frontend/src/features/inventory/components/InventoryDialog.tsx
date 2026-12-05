import { Button } from "@/components/ui/button";
import FormDialog from "@/components/FormDialog";
import InventoryForm from "./InventoryForm";
import type { Inventory } from "../types/inventory.types";

interface InventoryDialogProps {
  inventory?: Inventory;
}

const InventoryDialog = ({ inventory }: InventoryDialogProps) => {
  const isEdit = !!inventory;

  return (
    <FormDialog
      title={isEdit ? "Edit inventory stock" : "Create inventory stock"}
      // The create form carries the supplier table: wide enough for its
      // six columns to fit without scrolling (edit stays narrow).
      className={isEdit ? undefined : "max-w-2xl sm:max-w-2xl"}
      trigger={
        isEdit ? (
          <button type="button" className="text-success hover:text-success/80">
            Edit
          </button>
        ) : (
          <Button type="button">Create</Button>
        )
      }
    >
      <InventoryForm inventory={inventory} />
    </FormDialog>
  );
};

export default InventoryDialog;
