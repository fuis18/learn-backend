import { useMutation, useQueryClient } from "@tanstack/react-query";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { getErrorMessage } from "@/lib/errors";
import { deleteInventory } from "../../api/inventory.api";
import type { Inventory } from "../../types/inventory.types";

interface DeleteRowProps {
  inventory: Inventory;
}

const DeleteRow = ({ inventory }: DeleteRowProps) => {
  const queryClient = useQueryClient();
  const { alert, show, hide } = useAlert();

  const mutation = useMutation({
    mutationFn: () => deleteInventory(inventory.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["recipes"] });
      // Dropping a presentation can change the cheapest price per base
      // unit, which both caches (recipe totals and product prices) store.
      void queryClient.invalidateQueries({ queryKey: ["products"] });
      show({
        variant: "success",
        title: "Inventory item removed",
        description: `"${inventory.name}" was successfully removed.`,
      });
    },
    onError: (error) => {
      show({
        variant: "error",
        title: "Error while deleting",
        description: getErrorMessage(error, "The item could not be deleted"),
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
