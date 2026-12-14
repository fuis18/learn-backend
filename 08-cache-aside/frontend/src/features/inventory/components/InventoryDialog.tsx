import { Button } from "@/components/ui/button";
import FormDialog from "@/components/FormDialog";
import InventoryForm from "./InventoryForm";
import type { Inventory } from "../types/inventory.types";

interface InventoryDialogProps {
  inventory?: Inventory;
  /** Pre-selects the ingredient on create (ignored when editing). */
  defaultIngredientId?: number;
  /** Stretches the create trigger to the container's full width. */
  fullWidth?: boolean;
}

const InventoryDialog = ({
  inventory,
  defaultIngredientId,
  fullWidth = false,
}: InventoryDialogProps) => {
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
          <Button
            type="button"
            variant={fullWidth ? "outline" : "default"}
            className={fullWidth ? "w-full" : undefined}
          >
            {fullWidth ? "+ Add presentation" : "Create"}
          </Button>
        )
      }
    >
      <InventoryForm
        inventory={inventory}
        defaultIngredientId={defaultIngredientId}
      />
    </FormDialog>
  );
};

export default InventoryDialog;
