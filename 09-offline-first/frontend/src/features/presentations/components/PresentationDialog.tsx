import { Button } from "@/components/ui/button";
import FormDialog from "@/components/FormDialog";
import PresentationForm from "./PresentationForm";
import type { Presentation } from "../types/presentations.types";

interface PresentationDialogProps {
  presentation?: Presentation;
  /** Pre-selects the supplier on create (ignored when editing). */
  defaultSupplierId?: number;
  /** Stretches the create trigger to the container's full width. */
  fullWidth?: boolean;
}

const PresentationDialog = ({
  presentation,
  defaultSupplierId,
  fullWidth = false,
}: PresentationDialogProps) => {
  const isEdit = !!presentation;

  return (
    <FormDialog
      title={isEdit ? "Edit presentation" : "Create presentation"}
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
      <PresentationForm
        presentation={presentation}
        defaultSupplierId={defaultSupplierId}
      />
    </FormDialog>
  );
};

export default PresentationDialog;
