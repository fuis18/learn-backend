import { createContext, useContext } from "react";
import type { ReactElement, ReactNode } from "react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import AlertDialog from "@/components/AlertDialog";
import { useAlert, type AlertState } from "@/hooks/useAlert";

interface DetailsDialogContextValue {
  close: () => void;
  show: (alert: Omit<AlertState, "open">) => void;
}

const DetailsDialogContext = createContext<DetailsDialogContextValue | null>(
  null,
);

export function useDetailsDialog() {
  const ctx = useContext(DetailsDialogContext);
  if (!ctx) {
    throw new Error("useDetailsDialog must be used within a <DetailsDialog>");
  }
  return ctx;
}

interface DetailsDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: ReactNode;
  children: ReactNode;
  /** Optional trigger rendered inside the dialog (for uncontrolled usage). */
  trigger?: ReactElement;
  className?: string;
  alertActionLabel?: string;
}

const DetailsDialog = ({
  open,
  onOpenChange,
  title,
  children,
  trigger,
  className = "max-w-md sm:max-w-md",
  alertActionLabel = "Close",
}: DetailsDialogProps) => {
  const { alert, show, hide } = useAlert();

  const value = {
    close: () => onOpenChange(false),
    show,
  };

  return (
    <DetailsDialogContext.Provider value={value}>
      <Dialog open={open} onOpenChange={onOpenChange}>
        {trigger && <DialogTrigger render={trigger} />}

        <DialogContent className={className}>
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
          </DialogHeader>

          {children}
        </DialogContent>

        <AlertDialog
          open={alert.open}
          onOpenChange={(next) => {
            if (!next) hide();
          }}
          variant={alert.variant}
          title={alert.title}
          description={alert.description}
          actionLabel={alertActionLabel}
        />
      </Dialog>
    </DetailsDialogContext.Provider>
  );
};

export default DetailsDialog;
