import {
  saveDatasetsAsCsv,
  saveDatasetsAsExcel,
  saveDatasetsAsOds,
  type ExportDataset,
} from "@/lib/exportDataset";
import { buildIngredientsDatasets } from "@/features/ingredients/utils/exportIngredients";
import { buildSuppliersDatasets } from "@/features/suppliers/utils/exportSuppliers";
import { buildInventoryDatasets } from "@/features/inventory/utils/exportInventory";
import { buildRecipesDatasets } from "@/features/recipes/utils/exportRecipes";
import { buildProductsDatasets } from "@/features/products/utils/exportProducts";
import {
  DATA_CARDS,
  getFileStem,
  type DataCardId,
} from "./categories";

const BUILDERS: Record<DataCardId, () => Promise<ExportDataset[]>> = {
  ingredients: buildIngredientsDatasets,
  suppliers: buildSuppliersDatasets,
  inventory: buildInventoryDatasets,
  recipes: buildRecipesDatasets,
  products: buildProductsDatasets,
};

const orderedSelection = (cardIds: DataCardId[]) => {
  const wanted = new Set(cardIds);
  return DATA_CARDS.filter((card) => wanted.has(card.id)).map(
    (card) => card.id,
  );
};

const buildSelection = async (cardIds: DataCardId[]) => {
  const ids = orderedSelection(cardIds);
  if (ids.length === 0) return { ids, entries: [] };

  const built = await Promise.all(
    ids.map(async (cardId) => ({
      cardId,
      datasets: await BUILDERS[cardId](),
    })),
  );
  return {
    ids,
    entries: built.flatMap(({ cardId, datasets }) =>
      datasets.map((dataset) => ({ cardId, dataset })),
    ),
  };
};

/**
 * Gives each sheet a unique name so a combined workbook never collides
 * (recipes "Ingredients" vs the ingredients catalog "Ingredients").
 *
 * The loser takes the file name of its dataset (`recipe_ingredients`): that
 * stem is one of the aliases `findCategoryBySheet` matches, so the workbook
 * imports back as-is. The `${cardId} ${sheetName}` of older exports remains
 * as a second option, and older files are still readable through the prefix
 * fallback of `findCategoryBySheet`.
 */
function withUniqueSheetNames(
  entries: { cardId: DataCardId; dataset: ExportDataset }[],
): ExportDataset[] {
  const used = new Set<string>();
  return entries.map(({ cardId, dataset }) => {
    let sheetName = dataset.sheetName;
    if (used.has(sheetName)) {
      sheetName = getFileStem(dataset.fileName).slice(0, 31);
    }
    if (used.has(sheetName)) {
      sheetName = `${cardId} ${dataset.sheetName}`.slice(0, 31);
    }
    let counter = 2;
    while (used.has(sheetName)) {
      sheetName = `${dataset.sheetName} ${counter}`.slice(0, 31);
      counter++;
    }
    used.add(sheetName);
    return { ...dataset, sheetName };
  });
}

/** One Excel workbook with one sheet per dataset of the selected cards. */
export async function exportSelectedExcel(
  cardIds: DataCardId[],
): Promise<string | null> {
  const { ids, entries } = await buildSelection(cardIds);
  if (ids.length === 0) return null;

  const datasets = withUniqueSheetNames(entries);
  const defaultName = ids.length === 1 ? `${ids[0]}.xlsx` : "data.xlsx";
  return saveDatasetsAsExcel(datasets, defaultName);
}

/** One OpenDocument spreadsheet with one sheet per dataset of the selected cards. */
export async function exportSelectedOds(
  cardIds: DataCardId[],
): Promise<string | null> {
  const { ids, entries } = await buildSelection(cardIds);
  if (ids.length === 0) return null;

  const datasets = withUniqueSheetNames(entries);
  const defaultName = ids.length === 1 ? `${ids[0]}.ods` : "data.ods";
  return saveDatasetsAsOds(datasets, defaultName);
}

/** One CSV file per dataset of the selected cards. */
export async function exportSelectedCsv(
  cardIds: DataCardId[],
): Promise<string | null> {
  const { ids, entries } = await buildSelection(cardIds);
  if (ids.length === 0) return null;

  return saveDatasetsAsCsv(entries.map((entry) => entry.dataset));
}
