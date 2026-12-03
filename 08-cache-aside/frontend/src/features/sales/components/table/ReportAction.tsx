import { Button } from "@/components/ui/button";
import { Flag } from "lucide-react";

interface ReportActionProps {
  saleId: number;
  isReported: boolean;
  onReport: (saleId: number) => void;
}

export function ReportAction({
  saleId,
  isReported,
  onReport,
}: ReportActionProps) {
  return (
    <Button
      variant="ghost"
      size="sm"
      className="h-min"
      disabled={isReported}
      onClick={(e) => {
        e.stopPropagation();
        onReport(saleId);
      }}
      title="Report sale"
    >
      <Flag
        className={isReported ? "text-muted-foreground" : "text-destructive"}
      />
    </Button>
  );
}
