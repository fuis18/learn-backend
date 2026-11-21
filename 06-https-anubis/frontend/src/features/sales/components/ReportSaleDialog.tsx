import { useState } from "react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { Button } from "@/components/ui/button";

interface ReportSaleDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSubmit: (reason: string) => void;
}

const MIN_REASON_LENGTH = 10;

const ReportSaleDialog = ({
  open,
  onOpenChange,
  onSubmit,
}: ReportSaleDialogProps) => {
  const [reason, setReason] = useState("");

  const canSubmit = reason.trim().length >= MIN_REASON_LENGTH;

  const handleSubmit = () => {
    if (!canSubmit) return;
    onSubmit(reason.trim());
    setReason("");
  };

  const handleOpenChange = (value: boolean) => {
    if (!value) setReason("");
    onOpenChange(value);
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>Report sale</DialogTitle>
        </DialogHeader>

        <div className="flex flex-col gap-2">
          <Label htmlFor="report-reason">Reason for reporting</Label>
          <Textarea
            id="report-reason"
            placeholder={`Describe the reason for the report (minimum ${MIN_REASON_LENGTH} characters)...`}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            rows={4}
          />
        </div>

        <p className="text-xs text-muted-foreground">
          {reason.trim().length}/{MIN_REASON_LENGTH} minimum characters
        </p>

        <div className="flex justify-end">
          <Button disabled={!canSubmit} onClick={handleSubmit}>
            Send
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
};

export default ReportSaleDialog;
