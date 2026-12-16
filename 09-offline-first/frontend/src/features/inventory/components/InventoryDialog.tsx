import { Button } from "@/components/ui/button";
import FormDialog from "@/components/FormDialog";
import InventoryForm from "./InventoryForm";
import type { Inventory } from "../types/inventory.types";

interface InventoryDialogProps {
  inventory?: Inventory;
  /** Pre-selects the ingredient on create (ignored when editing): the
   *  accordion panel of an ingredient adds offers for it, so the form has
   *  no ingredient field to fill. */
  defaultIngredientId?: number;
  /** Name of that ingredient, used in the dialog title on create. */
  defaultIngredientName?: string;
  /** Pre-selects the supplier on create (ignored when editing): the
   *  accordion panel of a supplier adds offers it sells. */
  defaultSupplierId?: number;
}

const InventoryDialog = ({
  inventory,
  defaultIngredientId,
  defaultIngredientName,
  defaultSupplierId,
}: InventoryDialogProps) => {
  const isEdit = !!inventory;
  const ingredientName = inventory?.ingredient.name ?? defaultIngredientName;

  const title = isEdit
    ? "Edit offer"
    : `Add offer${ingredientName ? `: ${ingredientName}` : ""}`;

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
        defaultSupplierId={defaultSupplierId}
      />
    </FormDialog>
  );
};

export default InventoryDialog;
