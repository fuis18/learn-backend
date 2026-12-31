import {
  CircleCheck,
  CircleX,
  TriangleAlert,
} from "lucide-react";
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

export type AlertVariant = "success" | "warning" | "error";

export interface AlertItem {
  label: string;
  ok: boolean;
  detail?: string;
}

interface AlertDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  variant?: AlertVariant;
  /** Per-item results: all ok = success, mixed = warning, all failed = error. */
  items?: AlertItem[];
  actionLabel?: string;
  /** When provided, renders a confirm dialog with cancel + confirm buttons. */
  onConfirm?: () => void;
  confirmLabel?: string;
  cancelLabel?: string;
  /** Disables the confirm button and blocks closing while true. */
  loading?: boolean;
}

const ICON_STYLES: Record<AlertVariant, string> = {
  success: "bg-success/15 text-success",
  warning: "bg-amber-500/15 text-amber-600",
  error: "bg-destructive/15 text-destructive",
};

const AlertIcon = ({ state }: { state: AlertVariant }) => {
  if (state === "success") return <CircleCheck className="size-4" />;
  if (state === "warning") return <TriangleAlert className="size-4" />;
  return <CircleX className="size-4" />;
};

const AlertDialog = ({
  open,
  onOpenChange,
  title,
  description,
  variant = "success",
  items,
  actionLabel = "Accept",
  onConfirm,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  loading = false,
}: AlertDialogProps) => {
  const hasItems = items !== undefined && items.length > 0;
  const state: AlertVariant = hasItems
    ? items.every((item) => item.ok)
      ? "success"
      : items.some((item) => item.ok)
        ? "warning"
        : "error"
    : variant;

  const isSuccess = state === "success";
  const isConfirm = onConfirm !== undefined;

  const handleOpenChange = (next: boolean) => {
    if (!next && loading) return;
    onOpenChange(next);
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className={cn("max-w-sm", hasItems && "max-w-lg")}>
        <DialogHeader className="gap-2">
          <div className="flex items-center gap-2">
            <span
              className={cn(
                "flex size-8 shrink-0 items-center justify-center rounded-full",
                ICON_STYLES[state],
              )}
            >
              <AlertIcon state={state} />
            </span>
            <DialogTitle>{title}</DialogTitle>
          </div>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>

        {hasItems && (
          <ul className="flex flex-col gap-2">
            {items.map((item, index) => (
              <li key={`${item.label}-${index}`} className="flex items-start gap-2">
                <span
                  className={cn(
                    "mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full",
                    item.ok
                      ? "bg-success/15 text-success"
                      : "bg-destructive/15 text-destructive",
                  )}
                >
                  {item.ok ? (
                    <CircleCheck className="size-3.5" />
                  ) : (
                    <CircleX className="size-3.5" />
                  )}
                </span>
                <div className="flex min-w-0 flex-col">
                  <span className="text-sm font-medium">{item.label}</span>
                  {item.detail && (
                    <span
                      className={cn(
                        "break-words text-xs",
                        item.ok
                          ? "text-muted-foreground"
                          : "text-destructive",
                      )}
                    >
                      {item.detail}
                    </span>
                  )}
                </div>
              </li>
            ))}
          </ul>
        )}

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
