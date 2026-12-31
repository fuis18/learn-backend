import { Check } from "lucide-react";
import { cn } from "cn";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import type { DataCardDef } from "../categories";
import type { DataMode } from "./DataModeControls";

interface DataCardProps {
  card: DataCardDef;
  mode: DataMode;
  selected?: boolean;
  onSelect?: () => void;
  onOpenImport?: () => void;
}

const DataCard = ({
  card,
  mode,
  selected = false,
  onSelect,
  onOpenImport,
}: DataCardProps) => {
  const isExport = mode === "export";

  const handleActivate = () => {
    if (isExport) onSelect?.();
    else onOpenImport?.();
  };

  return (
    <Card
      role="button"
      tabIndex={0}
      aria-pressed={isExport ? selected : undefined}
      aria-label={card.title}
      onClick={handleActivate}
      onKeyDown={(event) => {
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          handleActivate();
        }
      }}
      className={cn(
        "min-h-36 cursor-pointer text-left transition-all outline-none focus-visible:ring-3 focus-visible:ring-ring/50",
        isExport && selected && "ring-2 ring-primary",
        !isExport && "hover:ring-2 hover:ring-primary/60",
      )}
    >
      <CardHeader>
        <CardTitle>{card.title}</CardTitle>
        <CardDescription>{card.description}</CardDescription>
        {isExport && (
          <CardAction>
            <span
              className={cn(
                "flex size-6 items-center justify-center rounded-full border transition-colors",
                selected
                  ? "border-primary bg-primary text-primary-foreground"
                  : "border-border",
              )}
            >
              {selected && <Check className="size-4" />}
            </span>
          </CardAction>
        )}
      </CardHeader>
      {!isExport && (
        <CardContent>
          <p className="text-xs text-muted-foreground">
            Click to choose files
          </p>
        </CardContent>
      )}
    </Card>
  );
};

export default DataCard;
