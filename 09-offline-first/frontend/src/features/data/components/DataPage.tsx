import { useCallback, useEffect, useRef, useState } from "react";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { getErrorMessage } from "@/lib/errors";
import { DATA_CARDS, type DataCardDef, type DataCardId } from "../categories";
import {
  assignByFileNames,
  assignSourceCategory,
  canAcceptImport,
  canImportDirectly,
  executeImport,
  forceAssignCategory,
  loadImportSources,
  mergeSources,
  type ImportReportEntry,
  type ImportSource,
} from "../importFlow";
import {
  exportSelectedCsv,
  exportSelectedExcel,
  exportSelectedOds,
} from "../exportCombined";
import DataModeControls, {
  type DataMode,
  type ExportFormat,
} from "./DataModeControls";
import DataCard from "./DataCard";
import FilePickerDialog, { type PickerSelection } from "./FilePickerDialog";
import DataDropModal from "./DataDropModal";

const reportAlert = (report: ImportReportEntry[]) => {
  const allOk = report.every((entry) => entry.ok);
  const noneOk = report.every((entry) => !entry.ok);
  return {
    variant: allOk
      ? ("success" as const)
      : noneOk
        ? ("error" as const)
        : ("warning" as const),
    title: allOk
      ? "Import completed"
      : noneOk
        ? "Import failed"
        : "Import completed with errors",
    items: report.map((entry) => ({
      label: entry.item,
      ok: entry.ok,
      detail: entry.detail,
    })),
  };
};

/**
 * DataPage is the admin's single place for imports and exports. Import mode
 * shows one clickable card per catalog; export mode turns the cards into a
 * multi-selection. The sales export stays on the sales page because it
 * depends on the selected date range.
 *
 * Files can arrive three ways: through the card dialog inputs (explicit
 * categories, imported directly), by dropping them on a card dialog, or by
 * dragging them anywhere on the page. The last two open the wide drop modal,
 * which pre-assigns every file to the card's only category when there is
 * just one, and otherwise shows the name matching for review.
 */
const DataPage = () => {
  const [mode, setMode] = useState<DataMode>("import");
  const [format, setFormat] = useState<ExportFormat>("excel");
  const [selectedCards, setSelectedCards] = useState<Set<DataCardId>>(
    () => new Set(),
  );

  const [pickerCard, setPickerCard] = useState<DataCardDef | null>(null);
  const [pickerError, setPickerError] = useState<string | null>(null);
  const [pickerLoading, setPickerLoading] = useState(false);

  const [dropOpen, setDropOpen] = useState(false);
  const [dropCard, setDropCard] = useState<DataCardDef | null>(null);
  const [sources, setSources] = useState<ImportSource[]>([]);
  const [dropError, setDropError] = useState<string | null>(null);
  const [dropLoading, setDropLoading] = useState(false);

  const [exporting, setExporting] = useState(false);
  const { alert, show, hide } = useAlert();

  // Mirrors `dropOpen` synchronously: dragenter fires for every element the
  // drag passes over, and the ref keeps the modal from reopening (and
  // wiping its sources) on each of those events.
  const dropOpenRef = useRef(false);

  const openDropModal = useCallback(
    (card: DataCardDef | null, initialSources: ImportSource[] = []) => {
      setPickerCard(null);
      setPickerError(null);
      setPickerLoading(false);
      setDropCard(card);
      setSources(initialSources);
      setDropError(null);
      setDropLoading(false);
      setDropOpen(true);
      dropOpenRef.current = true;
    },
    [],
  );

  const handleFilesAdded = useCallback(
    async (files: File[], card: DataCardDef | null) => {
      setDropLoading(true);
      setDropError(null);

      const { sources: parsed, error } = await loadImportSources(files);
      if (error) {
        setDropError(error);
        setDropLoading(false);
        return;
      }

      // A card with a single category claims every dropped file, whatever
      // the file name says. Cards with several categories keep the
      // name-based matching for the review step.
      const assigned =
        card && card.categories.length === 1
          ? forceAssignCategory(parsed, card.categories[0].id)
          : parsed;

      setSources((prev) => mergeSources(prev, assigned));
      setDropLoading(false);
    },
    [],
  );

  const openDropWithFiles = (files: File[], card: DataCardDef | null) => {
    openDropModal(card);
    void handleFilesAdded(files, card);
  };

  const toggleCard = (cardId: DataCardId) => {
    setSelectedCards((prev) => {
      const next = new Set(prev);
      if (next.has(cardId)) next.delete(cardId);
      else next.add(cardId);
      return next;
    });
  };

  const handlePickerOpenChange = (next: boolean) => {
    if (!next && pickerLoading) return;
    setPickerCard(next ? pickerCard : null);
    if (!next) setPickerError(null);
  };

  const handlePickerImport = async (selection: PickerSelection) => {
    const card = pickerCard;
    if (!card || pickerLoading) return;

    setPickerLoading(true);
    setPickerError(null);

    const { sources: parsed, error } = await loadImportSources(
      selection.files.map((entry) => entry.file),
    );
    if (error) {
      setPickerError(error);
      setPickerLoading(false);
      return;
    }

    const assigned =
      selection.mode === "csv"
        ? assignByFileNames(
            parsed,
            selection.files.flatMap((entry) =>
              entry.categoryId
                ? [{ fileName: entry.file.name, categoryId: entry.categoryId }]
                : [],
            ),
          )
        : card.categories.length === 1
          ? forceAssignCategory(parsed, card.categories[0].id)
          : parsed;

    if (canImportDirectly(assigned)) {
      const report = await executeImport(assigned);
      setPickerCard(null);
      setPickerLoading(false);
      show(reportAlert(report));
      return;
    }

    // Not every required category is covered (extra sheets, unmatched
    // workbook): hand the files over to the wide review modal.
    openDropModal(card, assigned);
  };

  // Detects a file drag anywhere on the page: the wide drop modal replaces
  // whatever dialog is open, carrying the card that was being imported.
  useEffect(() => {
    if (mode !== "import") return;

    const isFileDrag = (event: DragEvent) =>
      Array.from(event.dataTransfer?.types ?? []).includes("Files");

    const handleDragEnter = (event: DragEvent) => {
      if (!isFileDrag(event) || dropOpenRef.current) return;
      openDropModal(pickerCard);
    };

    const handleDragOver = (event: DragEvent) => {
      if (isFileDrag(event)) event.preventDefault();
    };

    window.addEventListener("dragenter", handleDragEnter);
    window.addEventListener("dragover", handleDragOver);
    return () => {
      window.removeEventListener("dragenter", handleDragEnter);
      window.removeEventListener("dragover", handleDragOver);
    };
  }, [mode, pickerCard, openDropModal]);

  const handleContainerDrop = (event: React.DragEvent) => {
    event.preventDefault();
    const files = Array.from(event.dataTransfer.files ?? []);
    if (files.length === 0) return;
    openDropWithFiles(files, pickerCard);
  };

  const handleDropOpenChange = (next: boolean) => {
    if (!next && dropLoading) return;
    setDropOpen(next);
    dropOpenRef.current = next;
    if (!next) {
      setSources([]);
      setDropError(null);
      setDropCard(null);
    }
  };

  const handleAssign = (sourceId: string, categoryId: string | null) => {
    setSources((prev) => assignSourceCategory(prev, sourceId, categoryId));
  };

  const handleAccept = async () => {
    if (!canAcceptImport(sources) || dropLoading) return;

    setDropLoading(true);
    const report = await executeImport(sources);
    setDropOpen(false);
    dropOpenRef.current = false;
    setSources([]);
    setDropError(null);
    setDropCard(null);
    setDropLoading(false);
    show(reportAlert(report));
  };

  const handleExport = async () => {
    const ids = [...selectedCards];
    if (ids.length === 0) return;

    setExporting(true);
    try {
      const fileName =
        format === "excel"
          ? await exportSelectedExcel(ids)
          : format === "ods"
            ? await exportSelectedOds(ids)
            : await exportSelectedCsv(ids);
      if (fileName !== null) {
        show({
          variant: "success",
          title: "Export completed",
          description: `File created: ${fileName}`,
        });
      }
    } catch (err) {
      console.error("Error exporting:", err);
      show({
        variant: "error",
        title: "Export failed",
        description: getErrorMessage(
          err,
          "Could not export. Please try again.",
        ),
      });
    } finally {
      setExporting(false);
    }
  };

  return (
    <main className="flex flex-col gap-4">
      <DataModeControls
        mode={mode}
        onModeChange={setMode}
        format={format}
        onFormatChange={setFormat}
        selectedCount={selectedCards.size}
        exporting={exporting}
        onExport={() => void handleExport()}
      />

      <div
        data-testid="data-cards"
        className="grid gap-4 rounded-xl transition-all md:grid-cols-2 lg:grid-cols-3"
        onDrop={(event) => {
          if (mode !== "import") return;
          handleContainerDrop(event);
        }}
      >
        {DATA_CARDS.map((card) => (
          <DataCard
            key={card.id}
            card={card}
            mode={mode}
            selected={selectedCards.has(card.id)}
            onSelect={() => toggleCard(card.id)}
            onOpenImport={() => {
              setPickerError(null);
              setPickerCard(card);
            }}
          />
        ))}
      </div>

      <FilePickerDialog
        open={pickerCard !== null}
        onOpenChange={handlePickerOpenChange}
        card={pickerCard}
        error={pickerError}
        loading={pickerLoading}
        onImport={(selection) => void handlePickerImport(selection)}
        onDropFiles={(files) => openDropWithFiles(files, pickerCard)}
      />

      <DataDropModal
        open={dropOpen}
        onOpenChange={handleDropOpenChange}
        title={
          dropCard
            ? `Drop files for ${dropCard.title.toLowerCase()}`
            : undefined
        }
        description={
          dropCard
            ? dropCard.categories.length === 1
              ? `All files are assigned to ${dropCard.categories[0].label}. Review them and accept to import.`
              : `Match every file to a ${dropCard.title} category to continue.`
            : undefined
        }
        sources={sources}
        error={dropError}
        loading={dropLoading}
        onFilesAdded={(files) => void handleFilesAdded(files, dropCard)}
        onAssign={handleAssign}
        onAccept={() => void handleAccept()}
      />

      <AlertDialog
        open={alert.open}
        onOpenChange={(next) => {
          if (!next) hide();
        }}
        variant={alert.variant}
        title={alert.title}
        description={alert.description}
        items={alert.items}
      />
    </main>
  );
};

export default DataPage;
