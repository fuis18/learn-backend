import { useRef, useState } from "react";
import type { ReactElement } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { cn } from "cn";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { listIngredients } from "@/features/ingredients/api/ingredients.api";
import { listUnits } from "@/features/units";
import {
  createRecipe,
  listRecipes,
  updateRecipe,
} from "../api/recipes.api";
import {
  parseRecipesCsvFiles,
  parseRecipesWorkbook,
} from "../utils/parseRecipesFile";
import {
  buildFullInput,
  buildRecipeImports,
  recipeKey,
} from "../utils/importRecipes";
import type { RecipeImportRows } from "../utils/parseRecipesFile";
import type { RecipeImportLabels } from "../utils/importRecipes";
import { formatImportError, getFileExtension } from "@/lib/importFile";

interface RecipesImportDialogProps {
  trigger?: ReactElement;
  onImportSuccess?: () => void;
}

type ImportMode = "excel" | "csv";

const FALLBACK_ERROR = "Error importing recipes. Check your file.";

const FORMAT_OPTIONS: {
  value: ImportMode;
  label: string;
  description: string;
}[] = [
  {
    value: "excel",
    label: "Excel",
    description: "One workbook (.xlsx): Recipes, Steps and Ingredients sheets",
  },
  {
    value: "csv",
    label: "CSV",
    description: "Three files: recipes + steps + ingredients",
  },
];

const CSV_FIELDS: {
  key: "recipes" | "steps" | "ingredients";
  label: string;
  hint: string;
}[] = [
  { key: "recipes", label: "Recipes file", hint: "recipes.csv" },
  { key: "steps", label: "Steps file", hint: "recipe_steps.csv" },
  { key: "ingredients", label: "Ingredients file", hint: "recipe_ingredients.csv" },
];

const RecipesImportDialog = ({
  trigger,
  onImportSuccess,
}: RecipesImportDialogProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [mode, setMode] = useState<ImportMode>("excel");
  const [excelFile, setExcelFile] = useState<File | null>(null);
  const [csvFiles, setCsvFiles] = useState<
    Record<"recipes" | "steps" | "ingredients", File | null>
  >({ recipes: null, steps: null, ingredients: null });
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const { alert, show, hide } = useAlert();

  const reset = () => {
    setExcelFile(null);
    setCsvFiles({ recipes: null, steps: null, ingredients: null });
    setError(null);
  };

  const selectExcelFile = (f: File) => {
    if (![".xlsx", ".xls"].includes(getFileExtension(f.name))) {
      setError("Unsupported format. Use .xlsx or .xls");
      return;
    }
    setError(null);
    setExcelFile(f);
  };

  const selectCsvFile = (
    key: "recipes" | "steps" | "ingredients",
    f: File,
  ) => {
    if (getFileExtension(f.name) !== ".csv") {
      setError("Unsupported format. Use .csv");
      return;
    }
    setError(null);
    setCsvFiles((prev) => ({ ...prev, [key]: f }));
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
    setDragging(true);
  };

  const handleDragLeave = (e: React.DragEvent) => {
    e.preventDefault();
    setDragging(false);
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setDragging(false);
    const dropped = e.dataTransfer.files[0];
    if (dropped) selectExcelFile(dropped);
  };

  const csvComplete =
    csvFiles.recipes !== null &&
    csvFiles.steps !== null &&
    csvFiles.ingredients !== null;

  const ready = mode === "excel" ? excelFile !== null : csvComplete;

  const readRows = async (): Promise<{
    rows: RecipeImportRows;
    labels: RecipeImportLabels;
  }> => {
    if (mode === "excel") {
      return {
        rows: await parseRecipesWorkbook(excelFile as File),
        labels: {
          recipes: "Recipes sheet",
          steps: "Steps sheet",
          ingredients: "Ingredients sheet",
        },
      };
    }

    const files = csvFiles as Record<"recipes" | "steps" | "ingredients", File>;
    return {
      rows: await parseRecipesCsvFiles({
        recipes: files.recipes,
        steps: files.steps,
        ingredients: files.ingredients,
      }),
      labels: {
        recipes: files.recipes.name,
        steps: files.steps.name,
        ingredients: files.ingredients.name,
      },
    };
  };

  const handleImport = async () => {
    if (!ready || loading) return;

    setLoading(true);
    setError(null);

    // Everything is parsed, resolved and validated before the first POST so
    // a bad row never leaves a half-imported catalog behind.
    let created = 0;
    let skipped = 0;

    try {
      const [{ rows, labels }, existing, ingredients, units] =
        await Promise.all([
          readRows(),
          listRecipes(),
          listIngredients(),
          listUnits(),
        ]);

      const { drafts, skipped: skippedRecipes } = buildRecipeImports(rows, {
        recipes: existing,
        ingredients,
        units,
        labels,
      });
      skipped = skippedRecipes;

      // Recipes are created without their subrecipe steps first: the target
      // recipes may not exist yet. The ids are then used to rewrite them.
      const idByName = new Map(
        existing.map((recipe) => [recipeKey(recipe.name), recipe.id]),
      );

      for (const draft of drafts) {
        const recipe = await createRecipe(draft.create);
        idByName.set(recipeKey(draft.name), recipe.id);
        created++;
      }

      for (const draft of drafts) {
        if (!draft.hasSubRecipes) continue;
        const id = idByName.get(recipeKey(draft.name));
        if (id === undefined) continue;
        await updateRecipe(id, buildFullInput(draft, idByName));
      }

      setOpen(false);
      reset();
      void queryClient.invalidateQueries({ queryKey: ["recipes"] });
      show({
        variant: "success",
        title: "Import completed",
        description: `${created} recipe(s) imported, ${skipped} skipped (duplicates).`,
      });
      onImportSuccess?.();
    } catch (err) {
      console.error(err);
      const message = formatImportError(err, FALLBACK_ERROR);
      setError(
        created > 0
          ? `${message} ${created} recipe(s) were already created; import again to add the rest (duplicates are skipped).`
          : message,
      );
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Dialog
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          if (!next) reset();
        }}
      >
        <DialogTrigger
          render={
            trigger ?? (
              <Button type="button" variant="outline">
                Import
              </Button>
            )
          }
        />

        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>Import recipes</DialogTitle>
          </DialogHeader>

          <div
            className="flex flex-col gap-2"
            role="radiogroup"
            aria-label="Import recipes format"
          >
            {FORMAT_OPTIONS.map((option) => {
              const selected = option.value === mode;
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
                    name="recipes-import-format"
                    value={option.value}
                    checked={selected}
                    onChange={() => {
                      setMode(option.value);
                      setError(null);
                    }}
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

          {mode === "excel" ? (
            <>
              <Label
                htmlFor="recipe-file-input"
                onDragOver={handleDragOver}
                onDragLeave={handleDragLeave}
                onDrop={handleDrop}
                className={`flex flex-col gap-2 items-center justify-center border-2 border-dashed p-8 rounded cursor-pointer transition-colors ${
                  dragging ? "border-primary bg-primary/5" : "border-border"
                }`}
              >
                <span className="text-sm text-muted-foreground pointer-events-none">
                  Drag an Excel file here
                </span>
              </Label>

              <Input
                ref={inputRef}
                id="recipe-file-input"
                type="file"
                accept=".xlsx,.xls"
                className="hidden"
                onChange={(e) => {
                  const selected = e.target.files?.[0];
                  if (selected) selectExcelFile(selected);
                }}
              />
              <Button
                variant="outline"
                className="w-full"
                onClick={() => inputRef.current?.click()}
              >
                Search the device
              </Button>

              {excelFile && (
                <p className="text-sm text-success">
                  Selected file: {excelFile.name}
                </p>
              )}
            </>
          ) : (
            <div className="flex flex-col gap-3">
              {CSV_FIELDS.map((field) => (
                <div key={field.key} className="flex flex-col gap-1">
                  <Label htmlFor={`recipe-csv-${field.key}`}>
                    {field.label}
                  </Label>
                  <Input
                    id={`recipe-csv-${field.key}`}
                    type="file"
                    accept=".csv"
                    onChange={(e) => {
                      const selected = e.target.files?.[0];
                      if (selected) selectCsvFile(field.key, selected);
                    }}
                  />
                  {csvFiles[field.key] && (
                    <p className="text-xs text-success">
                      {csvFiles[field.key]?.name}
                    </p>
                  )}
                  <p className="text-xs text-muted-foreground">{field.hint}</p>
                </div>
              ))}

              <p className="text-xs text-muted-foreground">
                The three files come from the same export. Import is enabled
                once the three are selected.
              </p>
            </div>
          )}

          {error && <p className="text-sm text-destructive">{error}</p>}

          <Button
            disabled={!ready || loading}
            onClick={handleImport}
            className="w-full"
          >
            {loading ? "Importing..." : "Import"}
          </Button>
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

export default RecipesImportDialog;
