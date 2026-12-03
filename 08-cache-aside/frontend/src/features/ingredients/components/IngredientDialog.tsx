import { Button } from "@/components/ui/button";
import FormDialog from "@/components/FormDialog";
import IngredientForm from "./IngredientForm";
import type { Ingredient } from "../types/ingredients.types";

interface IngredientDialogProps {
  ingredient?: Ingredient;
}

const IngredientDialog = ({ ingredient }: IngredientDialogProps) => {
  const isEdit = !!ingredient;

  return (
    <FormDialog
      title={isEdit ? "Edit ingredient" : "Create ingredient"}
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
      <IngredientForm ingredient={ingredient} />
    </FormDialog>
  );
};

export default IngredientDialog;
