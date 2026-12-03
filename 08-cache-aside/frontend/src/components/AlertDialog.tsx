import { CircleAlert, CircleCheck } from "lucide-react";
import { cn } from "cn";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

export type AlertVariant = "success" | "error";

interface AlertDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  variant?: AlertVariant;
  actionLabel?: string;
  /** When provided, renders a confirm dialog with cancel + confirm buttons. */
  onConfirm?: () => void;
  confirmLabel?: string;
  cancelLabel?: string;
  /** Disables the confirm button and blocks closing while true. */
  loading?: boolean;
}

const AlertDialog = ({
  open,
  onOpenChange,
  title,
  description,
  variant = "success",
  actionLabel = "Accept",
  onConfirm,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  loading = false,
}: AlertDialogProps) => {
  const isSuccess = variant === "success";
  const isConfirm = onConfirm !== undefined;

  const handleOpenChange = (next: boolean) => {
    if (!next && loading) return;
    onOpenChange(next);
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="max-w-sm">
        <DialogHeader className="gap-2">
          <div className="flex items-center gap-2">
            <span
              className={cn(
                "flex size-8 shrink-0 items-center justify-center rounded-full",
                isSuccess
                  ? "bg-success/15 text-success"
                  : "bg-destructive/15 text-destructive",
              )}
            >
              {isSuccess ? (
                <CircleCheck className="size-4" />
              ) : (
                <CircleAlert className="size-4" />
              )}
            </span>
            <DialogTitle>{title}</DialogTitle>
          </div>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>

        <DialogFooter>
          {isConfirm ? (
            <>
              <DialogClose
                render={<Button type="button" variant="outline" />}
              >
                {cancelLabel}
              </DialogClose>
              <Button
                type="button"
                variant={isSuccess ? "default" : "destructive"}
                disabled={loading}
                onClick={onConfirm}
              >
                {confirmLabel}
              </Button>
            </>
          ) : (
            <DialogClose
              render={
                <Button
                  type="button"
                  variant={isSuccess ? "default" : "destructive"}
                />
              }
            >
              {actionLabel}
            </DialogClose>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
};

export default AlertDialog;
