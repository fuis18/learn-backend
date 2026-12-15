import { Button } from "@/components/ui/button";
import FormDialog from "@/components/FormDialog";
import InventoryForm from "./InventoryForm";
import type { Inventory } from "../types/inventory.types";

interface InventoryDialogProps {
  inventory?: Inventory;
  /** Pre-selects the ingredient on create (ignored when editing). */
  defaultIngredientId?: number;
  /** Name of that ingredient, used in the dialog title on create. */
  defaultIngredientName?: string;
}

const InventoryDialog = ({
  inventory,
  defaultIngredientId,
  defaultIngredientName,
}: InventoryDialogProps) => {
  const isEdit = !!inventory;
  const ingredientName = inventory?.ingredient.name ?? defaultIngredientName;

  const title = `${isEdit ? "Edit" : "Item"} ${ingredientName}`;

  return (
    <FormDialog
      title={title}
      trigger={
        isEdit ? (
          <button type="button" className="text-success hover:text-success/80">
            Edit
          </button>
        ) : (
          <Button type="button" variant="outline">
            + Add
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
