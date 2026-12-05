import { useState } from "react";
import type { ReactElement, ReactNode } from "react";
import { cn } from "cn";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Button } from "@/components/ui/button";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { getErrorMessage } from "@/lib/errors";

export interface ExportOption {
  value: string;
  label: string;
  description: string;
}

interface ExportDialogProps {
  trigger: ReactElement;
  title: string;
  options: ExportOption[];
  defaultValue?: string;
  /** Extra content rendered above the format options (e.g. range toggle). */
  children?: ReactNode;
  /** Performs the export and returns the created file name (may be null). */
  onExport: (value: string) => Promise<string | null>;
  successMessage: (fileName: string) => string;
  errorMessage?: string;
  successTitle?: string;
  errorTitle?: string;
  exportLabel?: string;
  loadingLabel?: string;
  /** Disables the export button (e.g. missing date range). */
  disabled?: boolean;
  className?: string;
}

const ExportDialog = ({
  trigger,
  title,
  options,
  defaultValue,
  children,
  onExport,
  successMessage,
  errorMessage = "Could not export. Please try again.",
  successTitle = "Export completed",
  errorTitle = "Export failed",
  exportLabel = "Export",
  loadingLabel = "Exporting...",
  disabled = false,
  className = "max-w-sm",
}: ExportDialogProps) => {
  const [open, setOpen] = useState(false);
  const [format, setFormat] = useState<string>(
    defaultValue ?? options[0]?.value ?? "",
  );
  const [loading, setLoading] = useState(false);
  const { alert, show, hide } = useAlert();

  const handleExport = async () => {
    setLoading(true);
    try {
      const fileName = await onExport(format);
      setOpen(false);
      // null means the user cancelled the save dialog: no feedback needed.
      if (fileName !== null) {
        show({
          variant: "success",
          title: successTitle,
          description: successMessage(fileName),
        });
      }
    } catch (err) {
      console.error("Error exporting:", err);
      show({
        variant: "error",
        title: errorTitle,
        description: getErrorMessage(err, errorMessage),
      });
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogTrigger render={trigger} />

        <DialogContent className={className}>
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
          </DialogHeader>

          {children}

          <div
            className="flex flex-col gap-2"
            role="radiogroup"
            aria-label={title}
          >
            {options.map((option) => {
              const selected = option.value === format;
              return (
                <Label
                  key={option.value}
                  className={cn(
                    "flex items-center gap-3 rounded-md border p-3 cursor-pointer transition-colors",
                    selected ? "border-primary bg-primary/5" : "border-border",
                  )}
                >
                  <input
                    type="radio"
                    name={`${title}-format`}
                    value={option.value}
                    checked={selected}
                    onChange={() => setFormat(option.value)}
                    className="accent-primary"
                  />
                  <div>
                    <p className="text-sm font-medium">{option.label}</p>
                    <p className="text-xs text-muted-foreground">
                      {option.description}
                    </p>
                  </div>
                </Label>
              );
            })}
          </div>

          <DialogFooter>
            <Button
              type="button"
              onClick={handleExport}
              disabled={loading || disabled}
              className="w-full"
            >
              {loading ? loadingLabel : exportLabel}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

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

export default ExportDialog;
