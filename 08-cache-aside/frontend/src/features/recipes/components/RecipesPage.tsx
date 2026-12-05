import { Button } from "@/components/ui/button";
import type { RecipeInput } from "../types/recipes.types";
import useRecipes from "../hooks/useRecipes";
import RecipesForm from "./RecipesForm";
import RecipesTable from "./RecipesTable";
import RecipesImportDialog from "./RecipesImportDialog";
import RecipesExportDialog from "./RecipesExportDialog";

const RecipesPage = () => {
  const {
    recipes,
    selectedId,
    selectedRecipe,
    isLoading,
    error,
    selectRecipe,
    startCreate,
    createRecipe,
    updateRecipe,
    deleteRecipe,
    refetch,
  } = useRecipes();

  const handleSubmit = async (data: RecipeInput) => {
    if (selectedRecipe) {
      await updateRecipe(selectedRecipe.id, data);
      return;
    }

    await createRecipe(data);
  };

  return (
    <main className="px-1 py-2">
      <div className="detail-master">
        <RecipesForm
          key={selectedRecipe?.id ?? "new"}
          recipe={selectedRecipe ?? undefined}
          recipes={recipes}
          onSubmit={handleSubmit}
          onCancel={startCreate}
        />

        <section className="min-w-0 space-y-2">
          <div className="flex flex-wrap items-end justify-between gap-2">
            <div>
              <h1 className="font-heading text-lg font-semibold">Recipes</h1>
              <p className="text-sm text-muted-foreground">
                {recipes.length} {recipes.length === 1 ? "recipe" : "recipes"}{" "}
                saved
              </p>
            </div>

            <div className="flex flex-wrap items-end gap-2">
              <RecipesImportDialog
                onImportSuccess={() => void refetch()}
                trigger={
                  <Button type="button" variant="outline">
                    Import
                  </Button>
                }
              />

              <RecipesExportDialog
                trigger={
                  <Button type="button" variant="outline">
                    Export
                  </Button>
                }
              />

              <Button type="button" onClick={startCreate}>
                New recipe
              </Button>
            </div>
          </div>

          <RecipesTable
            data={recipes}
            selectedId={selectedId}
            onSelect={selectRecipe}
            onDelete={(id) => void deleteRecipe(id)}
            isLoading={isLoading}
            error={error}
            onRetry={() => void refetch()}
          />
        </section>
      </div>
    </main>
  );
};

export default RecipesPage;
