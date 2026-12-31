import { useRef, useState } from "react";
import { CircleCheck, CircleX } from "lucide-react";
import { cn } from "cn";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { DATA_CARDS, getCategory } from "../categories";
import {
  canAcceptImport,
  getInvolvedCardIds,
  getMissingRequiredCategories,
  type ImportSource,
} from "../importFlow";

interface DataDropModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Defaults to the generic review title. */
  title?: string;
  /** Context line, e.g. which category the dropped files belong to. */
  description?: string;
  sources: ImportSource[];
  error?: string | null;
  loading?: boolean;
  onFilesAdded: (files: File[]) => void;
  onAssign: (sourceId: string, categoryId: string | null) => void;
  onAccept: () => void;
}

/**
 * Wide (near full screen) drop modal. It opens as soon as a file drag is
 * detected anywhere on the page, and holds the drop zone plus the review of
 * the parsed files and their categories.
 */
const DataDropModal = ({
  open,
  onOpenChange,
  title,
  description,
  sources,
  error,
  loading = false,
  onFilesAdded,
  onAssign,
  onAccept,
}: DataDropModalProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const [dragging, setDragging] = useState(false);

  const involved = getInvolvedCardIds(sources);
  const missing = getMissingRequiredCategories(sources);
  const canAccept = canAcceptImport(sources);

  const handleFiles = (files: File[]) => {
    if (files.length > 0) onFilesAdded(files);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex h-[calc(100vh-2rem)] max-w-[calc(100%-2rem)] flex-col overflow-y-auto sm:max-w-[calc(100%-2rem)]">
        <DialogHeader>
          <DialogTitle>{title ?? "Review import files"}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>

        <div
          onDragOver={(event) => {
            event.preventDefault();
            setDragging(true);
          }}
          onDragLeave={(event) => {
            event.preventDefault();
            setDragging(false);
          }}
          onDrop={(event) => {
            event.preventDefault();
            setDragging(false);
            handleFiles(Array.from(event.dataTransfer.files ?? []));
          }}
          className={cn(
            "flex min-h-40 flex-1 flex-col items-center justify-center gap-3 rounded-md border-2 border-dashed p-10 transition-colors sm:p-16",
            dragging ? "border-primary bg-primary/5" : "border-border",
          )}
        >
          <p className="text-sm text-muted-foreground sm:text-base">
            Drop CSV, Excel or ODS files here
          </p>
          <Input
            ref={inputRef}
            id="data-drop-modal-input"
            type="file"
            multiple
            accept=".csv,.xlsx,.xls,.ods"
            className="hidden"
            aria-label="Add import files"
            onChange={(event) => {
              handleFiles(Array.from(event.target.files ?? []));
              event.target.value = "";
            }}
          />
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => inputRef.current?.click()}
          >
            Search the device
          </Button>
        </div>

        {error && <p className="text-sm text-destructive">{error}</p>}

        {sources.length > 0 && (
          <div className="flex flex-col gap-2">
            <p className="text-xs font-medium text-muted-foreground">
              Files and categories
            </p>
            <ul className="flex flex-col gap-2">
              {sources.map((source) => (
                <li
                  key={source.id}
                  className="flex flex-col gap-2 rounded-md border p-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="flex min-w-0 flex-col">
                    <span className="truncate text-sm font-medium">
                      {source.label}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {source.autoMatched
                        ? `Auto-matched: ${getCategory(source.categoryId ?? "")?.label ?? source.categoryId}`
                        : source.categoryId
                          ? `Assigned: ${getCategory(source.categoryId)?.label ?? source.categoryId}`
                          : "Not assigned (ignored)"}
                    </span>
                  </div>
                  <select
                    aria-label={`Category for ${source.label}`}
                    className="h-8 rounded-lg border border-border bg-background px-2 text-sm"
                    value={source.categoryId ?? ""}
                    onChange={(event) =>
                      onAssign(source.id, event.target.value || null)
                    }
                  >
                    <option value="">Ignore</option>
                    {DATA_CARDS.map((card) => (
                      <optgroup key={card.id} label={card.title}>
                        {card.categories.map((category) => (
                          <option key={category.id} value={category.id}>
                            {category.label}
                          </option>
                        ))}
                      </optgroup>
                    ))}
                  </select>
                </li>
              ))}
            </ul>
          </div>
        )}

        {involved.length > 0 && (
          <div className="flex flex-col gap-2">
            <p className="text-xs font-medium text-muted-foreground">
              Required categories
            </p>
            <ul className="flex flex-col gap-2">
              {involved.map((cardId) => {
                const card = DATA_CARDS.find((item) => item.id === cardId);
                if (!card) return null;
                return (
                  <li
                    key={cardId}
                    className="flex flex-col gap-1 rounded-md border p-3"
                  >
                    <span className="text-sm font-medium">{card.title}</span>
                    <ul className="flex flex-col gap-1">
                      {card.categories.map((category) => {
                        const assigned = sources.some(
                          (source) => source.categoryId === category.id,
                        );
                        const isMissing =
                          category.required && !assigned && missing.some(
                            (entry) => entry.category.id === category.id,
                          );
                        if (!category.required && !assigned) return null;
                        return (
                          <li
                            key={category.id}
                            className="flex items-center gap-2 text-xs"
                          >
                            {assigned ? (
                              <CircleCheck className="size-3.5 text-success" />
                            ) : (
                              <CircleX className="size-3.5 text-destructive" />
                            )}
                            <span
                              className={cn(
                                isMissing && "text-destructive",
                              )}
                            >
                              {category.label}
                              {isMissing ? " (missing)" : ""}
                            </span>
                          </li>
                        );
                      })}
                    </ul>
                  </li>
                );
              })}
            </ul>
            {missing.length > 0 && (
              <p className="text-xs text-destructive">
                Missing required files:{" "}
                {missing
                  .map((entry) => `${entry.card.title} (${entry.category.label})`)
                  .join(", ")}
              </p>
            )}
          </div>
        )}

        <DialogFooter>
          <DialogClose render={<Button type="button" variant="outline" />}>
            Cancel
          </DialogClose>
          <Button
            type="button"
            disabled={!canAccept || loading}
            onClick={onAccept}
          >
            {loading ? "Importing..." : "Accept"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
};

export default DataDropModal;
