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
      title={isEdit ? "Edit inventory item" : "Create inventory item"}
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
