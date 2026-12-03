import { useState } from "react";
import type { ReactElement, ReactNode } from "react";
import DetailsDialog, { useDetailsDialog } from "@/components/DetailsDialog";

// Re-exported so existing imports keep working unchanged.
export const useFormDialog = useDetailsDialog;

interface FormDialogProps {
  trigger: ReactElement;
  title: ReactNode;
  children: ReactNode;
  className?: string;
  alertActionLabel?: string;
}

const FormDialog = ({
  trigger,
  title,
  children,
  className,
  alertActionLabel,
}: FormDialogProps) => {
  const [open, setOpen] = useState(false);

  return (
    <DetailsDialog
      open={open}
      onOpenChange={setOpen}
      title={title}
      trigger={trigger}
      className={className}
      alertActionLabel={alertActionLabel}
    >
      {children}
    </DetailsDialog>
  );
};

export default FormDialog;
