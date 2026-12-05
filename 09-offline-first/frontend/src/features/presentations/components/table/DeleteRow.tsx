import { useState } from "react";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { getErrorMessage } from "@/lib/errors";
import { useDeletePresentation } from "../../hooks/usePresentations";
import type { Presentation } from "../../types/presentations.types";

interface DeleteRowProps {
  presentation: Presentation;
}

/** Deletes a presentation after an explicit confirmation. The recipes and
 * products that costed their ingredients through it are recalculated on
 * the server. */
const DeleteRow = ({ presentation }: DeleteRowProps) => {
  const deletePresentation = useDeletePresentation();
  const { alert, show, hide } = useAlert();
  const [confirmOpen, setConfirmOpen] = useState(false);

  const handleDelete = () => {
    deletePresentation.mutate(presentation.id, {
      onSuccess: () => {
        setConfirmOpen(false);
        show({
          variant: "success",
          title: "Presentation removed",
          description: `The offer of ${presentation.ingredient.name} was successfully removed.`,
        });
      },
      onError: (error: unknown) => {
        setConfirmOpen(false);
        show({
          variant: "error",
          title: "Error while deleting",
          description: getErrorMessage(
            error,
            "The presentation could not be deleted",
          ),
        });
      },
    });
  };

  return (
    <>
      <button
        type="button"
        className="text-destructive hover:text-destructive/80"
        onClick={() => setConfirmOpen(true)}
      >
        Delete
      </button>

      <AlertDialog
        open={confirmOpen}
        onOpenChange={(next) => {
          if (!deletePresentation.isPending) setConfirmOpen(next);
        }}
        variant="error"
        title="Delete presentation"
        description={`"${presentation.supplier.name} — ${presentation.ingredient.name} (${presentation.packageQuantity} ${presentation.unit.abbreviation})" will be removed. Recipes and products that use the ingredient are recalculated.`}
        onConfirm={handleDelete}
        confirmLabel="Delete"
        loading={deletePresentation.isPending}
      />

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
