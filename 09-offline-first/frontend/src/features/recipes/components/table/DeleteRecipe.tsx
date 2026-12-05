import { useState } from "react";
import AlertDialog from "@/components/AlertDialog";
import type { Recipe } from "../../types/recipes.types";

interface DeleteRecipeProps {
  recipe: Recipe;
  onDelete: (id: number) => void;
}

const DeleteRecipe = ({ recipe, onDelete }: DeleteRecipeProps) => {
  const [open, setOpen] = useState(false);

  return (
    <>
      <button
        type="button"
        className="text-destructive hover:text-destructive/80"
        onClick={(event) => {
          event.stopPropagation();
          setOpen(true);
        }}
      >
        Delete
      </button>

      <AlertDialog
        open={open}
        onOpenChange={setOpen}
        variant="error"
        title="Delete recipe?"
        description={`"${recipe.name}" will be removed from the list.`}
        confirmLabel="Delete"
        cancelLabel="Cancel"
        onConfirm={() => {
          onDelete(recipe.id);
          setOpen(false);
        }}
      />
    </>
  );
};

export default DeleteRecipe;
