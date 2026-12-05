import { useMutation, useQueryClient } from "@tanstack/react-query";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { getErrorMessage } from "@/lib/errors";
import { deleteIngredient } from "../../api/ingredients.api";
import type { Ingredient } from "../../types/ingredients.types";

interface DeleteRowProps {
  ingredient: Ingredient;
}

const DeleteRow = ({ ingredient }: DeleteRowProps) => {
  const queryClient = useQueryClient();
  const { alert, show, hide } = useAlert();

  const mutation = useMutation({
    mutationFn: () => deleteIngredient(ingredient.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      void queryClient.invalidateQueries({ queryKey: ["recipes"] });
      show({
        variant: "success",
        title: "Ingredient removed",
        description: `"${ingredient.name}" was successfully removed.`,
      });
    },
    onError: (error) => {
      show({
        variant: "error",
        title: "Error while deleting",
        description: getErrorMessage(
          error,
          "The ingredient could not be deleted",
        ),
      });
    },
  });

  return (
    <>
      <button
        type="button"
        className="text-destructive hover:text-destructive/80"
        disabled={mutation.isPending}
        onClick={() => mutation.mutate()}
      >
        Delete
      </button>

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

export default DeleteRow;
