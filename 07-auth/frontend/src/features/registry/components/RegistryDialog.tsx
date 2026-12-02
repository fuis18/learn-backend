import { useNavigate } from "react-router";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { CURRENCY_FORMATTERS } from "@/config";

const totalFormatter = CURRENCY_FORMATTERS.USD;

interface RegistryDialogProps {
  open: boolean;
  total: number;
  date: Date | null;
  onClose: () => void;
}

const RegistryDialog = ({
  open,
  total,
  date,
  onClose,
}: RegistryDialogProps) => {
  const navigate = useNavigate();

  const handleViewSales = () => {
    onClose();
    navigate("/sales");
  };

  return (
    <Dialog open={open} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>Successful sale</DialogTitle>
          <DialogDescription
            render={<div />}
            className="flex flex-col items-center gap-1 pt-2"
          >
            <span className="text-3xl font-bold text-foreground">
              {totalFormatter.format(total)}
            </span>
            {date && (
              <span className="text-sm text-muted-foreground">
                {date.toLocaleDateString("es-PE", {
                  day: "2-digit",
                  month: "long",
                  year: "numeric",
                })}{" "}
                —{" "}
                {date.toLocaleTimeString("es-PE", {
                  hour: "2-digit",
                  minute: "2-digit",
                })}
              </span>
            )}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" onClick={handleViewSales}>
            See
          </Button>
          <Button autoFocus onClick={onClose}>
            Next
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
};

export default RegistryDialog;
