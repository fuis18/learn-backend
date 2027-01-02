import {
  formatImportError,
  getFileExtension,
  isBlankRow,
  parseCsv,
  pick,
  readWorkbookSheets,
  rowError,
  type RawRow,
} from "@/lib/importFile";
import {
  createIngredient,
  listIngredients,
} from "@/features/ingredients/api/ingredients.api";
import { ingredientSchema } from "@/features/ingredients/types/ingredients.types";
import type { CreateIngredient } from "@/features/ingredients/types/ingredients.types";
import { listUnits } from "@/features/units/api/units.api";
import {
  createSupplier,
  listSuppliers,
} from "@/features/suppliers/api/suppliers.api";
import {
  supplierSchema,
  type SupplierImportItem,
  type SupplierImportOffer,
  type SupplierInput,
} from "@/features/suppliers/types/suppliers.types";
import { listInventory } from "@/features/inventory/api/inventory.api";
import type { CreateInventory } from "@/features/inventory/types/inventory.types";
import {
  createRecipe,
  listRecipes,
} from "@/features/recipes/api/recipes.api";
import { buildRecipeImports } from "@/features/recipes/utils/importRecipes";
import type { RecipeImportRows } from "@/features/recipes/utils/parseRecipesFile";
import { runProductImport } from "@/features/products/utils/importProducts";
import type { ProductImportRows } from "@/features/products/utils/parseProductsFile";
import {
  DATA_CARDS,
  findCategoryByFile,
  findCategoryBySheet,
  getCard,
  getCategory,
  type DataCardDef,
  type DataCardId,
  type DataCategoryDef,
  type ImportFormat,
} from "./categories";

export interface ImportSource {
  id: string;
  /** Display label: the file name, or "file.xlsx › Sheet" for Excel sheets. */
  label: string;
  fileName: string;
  format: ImportFormat;
  sheetName?: string;
  rows: RawRow[];
  categoryId: string | null;
  autoMatched: boolean;
}

export interface ImportReportEntry {
  /** Card title shown in the status alert. */
  item: string;
  /** Card id that was imported. */
  category: DataCardId;
  ok: boolean;
  detail: string;
}

interface ParsedTable {
  fileName: string;
  format: ImportFormat;
  sheetName?: string;
  rows: RawRow[];
}

const FALLBACK_ERRORS: Record<DataCardId, string> = {
  ingredients: "Error importing ingredients. Check your file.",
  suppliers: "Error importing suppliers. Check your file.",
  inventory: "Error importing inventory. Check your file.",
  recipes: "Error importing recipes. Check your file.",
  products: "Error importing products. Check your file.",
};

const CARD_ORDER: DataCardId[] = [
  "ingredients",
  "suppliers",
  "inventory",
  "recipes",
  "products",
];

export function classifyFileFormat(fileName: string): ImportFormat | null {
  const ext = getFileExtension(fileName);
  if (ext === ".csv") return "csv";
  // .ods workbooks are workbook files too (SheetJS parses them like Excel
  // ones), so they share the "excel" bucket: multi-sheet, sheet matching.
  if (ext === ".xlsx" || ext === ".xls" || ext === ".ods") return "excel";
  return null;
}

/**
 * Rejects unsupported extensions and mixed workbook/CSV selections. Returns
 * an error message, or null when the selection is valid.
 */
export function validateFileNames(files: { name: string }[]): string | null {
  if (files.length === 0) return "Select at least one file.";

  const formats = new Set<ImportFormat>();
  for (const file of files) {
    const format = classifyFileFormat(file.name);
    if (!format) return "Unsupported format. Use .csv, .xlsx, .xls or .ods";
    formats.add(format);
  }

  if (formats.size > 1) {
    return "Do not mix Excel, ODS and CSV files in the same selection.";
  }

  return null;
}

const sourceId = (fileName: string, sheetName?: string) =>
  sheetName ? `${fileName}#${sheetName}` : fileName;

const sourceLabel = (fileName: string, sheetName?: string) =>
  sheetName ? `${fileName} › ${sheetName}` : fileName;

/** Matches each parsed table to a category, by sheet name or file name. */
export function autoMatchTables(tables: ParsedTable[]): ImportSource[] {
  const sheetsByFile = new Map<string, number>();
  for (const table of tables) {
    if (!table.sheetName) continue;
    sheetsByFile.set(
      table.fileName,
      (sheetsByFile.get(table.fileName) ?? 0) + 1,
    );
  }

  const categories = tables.map((table) => {
    if (!table.sheetName) return findCategoryByFile(table.fileName);
    return findCategoryBySheet(table.sheetName);
  });

  // "Ingredients" is a sheet of both the recipe workbook and the ingredient
  // catalog. When the workbook also has Recipes/Steps sheets, its
  // Ingredients sheet belongs to the recipe card — unless another sheet
  // already claims that category ("recipe_ingredients", or the
  // `${cardId} ${sheetName}` of older exports): then the plain Ingredients
  // sheet is the catalog's and must keep its own category.
  const recipeIngredient = getCategory("recipes:ingredients");
  for (const fileName of sheetsByFile.keys()) {
    const indices = tables
      .map((table, index) =>
        table.sheetName && table.fileName === fileName ? index : -1,
      )
      .filter((index) => index >= 0);
    const looksLikeRecipeBook = indices.some((index) => {
      const id = categories[index]?.id;
      return id === "recipes:recipes" || id === "recipes:steps";
    });
    if (!looksLikeRecipeBook) continue;
    if (indices.some((index) => categories[index]?.id === "recipes:ingredients"))
      continue;
    for (const index of indices) {
      if (categories[index]?.id === "ingredients:ingredients") {
        categories[index] = recipeIngredient;
      }
    }
  }

  const used = new Set<string>();

  return tables.map((table, index) => {
    let category = categories[index];

    // A single-sheet workbook named like a category (ingredients.xlsx) can
    // rely on its file name when the sheet name is generic (Sheet1).
    if (
      !category &&
      table.sheetName &&
      sheetsByFile.get(table.fileName) === 1
    ) {
      category = findCategoryByFile(table.fileName);
    }

    let categoryId: string | null = null;
    if (category && !used.has(category.id)) {
      categoryId = category.id;
      used.add(category.id);
    }

    return {
      id: sourceId(table.fileName, table.sheetName),
      label: sourceLabel(table.fileName, table.sheetName),
      fileName: table.fileName,
      format: table.format,
      sheetName: table.sheetName,
      rows: table.rows,
      categoryId,
      autoMatched: categoryId !== null,
    };
  });
}

/**
 * Reads and parses the selected files into import sources. CSV files yield
 * one source each; an Excel workbook yields one source per sheet.
 */
export async function loadImportSources(
  files: File[],
): Promise<{ sources: ImportSource[]; error: string | null }> {
  const formatError = validateFileNames(files);
  if (formatError) return { sources: [], error: formatError };

  try {
    const parsed = await Promise.all(
      files.map(async (file): Promise<ParsedTable[]> => {
        const format = classifyFileFormat(file.name) as ImportFormat;

        if (format === "csv") {
          const rows = await parseCsv(file);
          return [{ fileName: file.name, format, rows }];
        }

        const sheets = await readWorkbookSheets(file);
        return Object.entries(sheets).map(([sheetName, rows]) => ({
          fileName: file.name,
          format,
          sheetName,
          rows,
        }));
      }),
    );

    return { sources: autoMatchTables(parsed.flat()), error: null };
  } catch (err) {
    console.error(err);
    return {
      sources: [],
      error: formatImportError(err, "Error reading file."),
    };
  }
}

/** Adds new sources, replacing ones with the same id and freeing duplicates. */
export function mergeSources(
  existing: ImportSource[],
  incoming: ImportSource[],
): ImportSource[] {
  const byId = new Map(existing.map((source) => [source.id, source]));
  for (const source of incoming) byId.set(source.id, source);

  const merged = [...byId.values()];
  const seen = new Set<string>();
  for (let index = merged.length - 1; index >= 0; index--) {
    const categoryId = merged[index].categoryId;
    if (!categoryId) continue;
    if (seen.has(categoryId)) {
      merged[index] = { ...merged[index], categoryId: null, autoMatched: false };
    } else {
      seen.add(categoryId);
    }
  }
  return merged;
}

/** Assigns a source to a category, clearing that category from other sources. */
export function assignSourceCategory(
  sources: ImportSource[],
  sourceIdToAssign: string,
  categoryId: string | null,
): ImportSource[] {
  return sources.map((source) => {
    if (source.id === sourceIdToAssign) {
      return { ...source, categoryId, autoMatched: false };
    }
    if (categoryId && source.categoryId === categoryId) {
      return { ...source, categoryId: null, autoMatched: false };
    }
    return source;
  });
}

/**
 * Assigns every source to the only category of a card, ignoring file names.
 * The source that already auto-matched the category keeps it, otherwise the
 * first one does; the rest are cleared so the review modal shows them as
 * ignored instead of silently importing the wrong table.
 */
export function forceAssignCategory(
  sources: ImportSource[],
  categoryId: string,
): ImportSource[] {
  if (sources.length === 0) return sources;

  const alreadyAssigned = sources.findIndex(
    (source) => source.categoryId === categoryId,
  );
  const autoMatched = sources.findIndex((source) => source.autoMatched);
  const keeperIndex =
    alreadyAssigned !== -1
      ? alreadyAssigned
      : autoMatched !== -1
        ? autoMatched
        : 0;

  return sources.map((source, index) =>
    index === keeperIndex
      ? {
          ...source,
          categoryId,
          autoMatched: source.categoryId === categoryId,
        }
      : { ...source, categoryId: null, autoMatched: false },
  );
}

/**
 * Assigns sources to categories by file name, as chosen in the per-category
 * file inputs of the card dialog. Sources without a mapping stay unassigned.
 */
export function assignByFileNames(
  sources: ImportSource[],
  mapping: { fileName: string; categoryId: string }[],
): ImportSource[] {
  const categoryIdByFile = new Map(
    mapping.map((entry) => [entry.fileName, entry.categoryId]),
  );

  return sources.map((source) => ({
    ...source,
    categoryId: categoryIdByFile.get(source.fileName) ?? null,
    autoMatched: false,
  }));
}

export function getInvolvedCardIds(sources: ImportSource[]): DataCardId[] {
  const ids = new Set<DataCardId>();
  for (const source of sources) {
    if (!source.categoryId) continue;
    const category = getCategory(source.categoryId);
    if (category) ids.add(category.cardId);
  }
  return DATA_CARDS.filter((card) => ids.has(card.id)).map((card) => card.id);
}

export interface MissingCategory {
  card: DataCardDef;
  category: DataCategoryDef;
}

/**
 * Required categories of every involved card that still have no source.
 */
export function getMissingRequiredCategories(
  sources: ImportSource[],
): MissingCategory[] {
  const assigned = new Set(
    sources
      .map((source) => source.categoryId)
      .filter((id): id is string => id !== null),
  );

  const missing: MissingCategory[] = [];
  for (const cardId of getInvolvedCardIds(sources)) {
    const card = getCard(cardId);
    for (const category of card.categories) {
      if (category.required && !assigned.has(category.id)) {
        missing.push({ card, category });
      }
    }
  }
  return missing;
}

export function canAcceptImport(sources: ImportSource[]): boolean {
  if (getInvolvedCardIds(sources).length === 0) return false;
  return getMissingRequiredCategories(sources).length === 0;
}

/** True when every source matched a name and no required category is missing. */
export function canImportDirectly(sources: ImportSource[]): boolean {
  return (
    sources.length > 0 &&
    sources.every((source) => source.categoryId !== null) &&
    canAcceptImport(sources)
  );
}

function rowsOf(
  sources: ImportSource[],
  categoryId: string,
): { rows: RawRow[]; label: string } {
  const source = sources.find((item) => item.categoryId === categoryId);
  if (!source) {
    const category = getCategory(categoryId);
    throw new Error(
      `Missing required file for ${category?.cardId ?? categoryId} (${category?.label ?? categoryId}).`,
    );
  }
  return { rows: source.rows, label: source.label };
}

const offerKey = (offer: {
  supplierId: number | string;
  ingredientId: number;
  packageQuantity: number;
  unitId: number;
  price: number;
}) =>
  [
    offer.supplierId,
    offer.ingredientId,
    offer.packageQuantity,
    offer.unitId,
    offer.price,
  ].join("|");

async function importIngredients(sources: ImportSource[]): Promise<string> {
  const { rows, label: fileName } = rowsOf(sources, "ingredients:ingredients");

  const [units, existing] = await Promise.all([
    listUnits(),
    listIngredients(),
  ]);

  const seen = new Set(
    existing.map((item) => item.name.trim().toLowerCase()),
  );
  const pending: CreateIngredient[] = [];
  let skipped = 0;

  rows.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${fileName})`;
    const name = pick(row, "name");

    const unitValue = pick(
      row,
      "unitId",
      "unit",
      "primaryUnit",
      "primary_unit",
      "baseUnit",
      "base_unit",
    );
    const typeValue = pick(row, "unitType", "unit_type", "type");

    const unit = /^\d+$/.test(unitValue)
      ? units.find((item) => item.id === Number(unitValue))
      : units.find(
          (item) =>
            item.abbreviation.toLowerCase() === unitValue.toLowerCase() ||
            item.name.toLowerCase() === unitValue.toLowerCase(),
        ) ??
        units.find((item) => item.unitType === typeValue && item.isPrimary);

    if (!unit) {
      throw rowError(
        label,
        `unknown unit "${unitValue || typeValue}" for ${name || "this row"}`,
      );
    }

    if (!unit.isPrimary) {
      throw rowError(
        label,
        `"${unit.abbreviation}" is not a primary unit. Ingredients are created in the base unit of their type (g, ml, unit).`,
      );
    }

    const stock = Number(pick(row, "stock")) || 0;

    const parsed = ingredientSchema.safeParse({
      name,
      stock,
      unitId: unit.id,
    });
    if (!parsed.success) {
      throw rowError(label, formatImportError(parsed.error, "invalid row"));
    }

    const key = parsed.data.name.trim().toLowerCase();
    if (seen.has(key)) {
      skipped++;
      return;
    }

    seen.add(key);
    pending.push(parsed.data);
  });

  const result =
    pending.length > 0
      ? await createIngredient(pending)
      : { imported: 0, skipped };

  return `${result.imported} ingredient(s) imported, ${skipped} skipped (duplicate names).`;
}

async function importSuppliers(sources: ImportSource[]): Promise<string> {
  const { rows, label: fileName } = rowsOf(sources, "suppliers:suppliers");
  const existing = await listSuppliers();

  const supplierKeys = new Set(
    existing.map((supplier) => supplier.name.trim().toLowerCase()),
  );
  const pendingSuppliers: SupplierInput[] = [];
  let skipped = 0;

  rows.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${fileName})`;
    const parsed = supplierSchema.safeParse({
      name: pick(row, "name", "supplier"),
      contact_email: pick(row, "contact_email", "contactEmail", "email"),
      phone: pick(row, "phone"),
    });
    if (!parsed.success) {
      throw rowError(label, formatImportError(parsed.error, "invalid row"));
    }

    const key = parsed.data.name.trim().toLowerCase();
    if (supplierKeys.has(key)) {
      skipped++;
      return;
    }

    supplierKeys.add(key);
    pendingSuppliers.push(parsed.data);
  });

  if (pendingSuppliers.length > 0) {
    await createSupplier(pendingSuppliers);
  }

  return `${pendingSuppliers.length} supplier(s) imported, ${skipped} skipped (duplicates).`;
}

async function importInventory(sources: ImportSource[]): Promise<string> {
  const { rows, label: fileName } = rowsOf(sources, "inventory:inventory");

  const [existing, ingredients, units, offers] = await Promise.all([
    listSuppliers(),
    listIngredients(),
    listUnits(),
    listInventory(),
  ]);

  const supplierByName = new Map(
    existing.map((supplier) => [supplier.name.trim().toLowerCase(), supplier]),
  );
  const ingredientByName = new Map(
    ingredients.map((ingredient) => [
      ingredient.name.trim().toLowerCase(),
      ingredient,
    ]),
  );
  const unitById = new Map(units.map((unit) => [unit.id, unit]));
  const unitByAlias = new Map(
    units.flatMap((unit) => [
      [unit.abbreviation.trim().toLowerCase(), unit] as const,
      [unit.name.trim().toLowerCase(), unit] as const,
    ]),
  );
  const seenOffers = new Set(offers.map(offerKey));

  const pendingOffers: CreateInventory[] = [];
  let skipped = 0;

  rows.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${fileName})`;

    const supplierName = pick(
      row,
      "supplier",
      "supplier_name",
      "supplierName",
    );
    const supplier = supplierByName.get(supplierName.trim().toLowerCase());
    if (!supplier) {
      throw rowError(
        label,
        `unknown supplier "${supplierName}" — import the suppliers first`,
      );
    }

    const ingredientName = pick(
      row,
      "ingredient",
      "ingredient_name",
      "ingredientName",
    );
    const ingredient = ingredientByName.get(
      ingredientName.trim().toLowerCase(),
    );
    if (!ingredient) {
      throw rowError(
        label,
        `unknown ingredient "${ingredientName}" — import the ingredients first`,
      );
    }

    const packageQuantity = Number(
      pick(row, "package_quantity", "packageQuantity", "quantity"),
    );
    if (!Number.isFinite(packageQuantity) || packageQuantity <= 0) {
      throw rowError(label, "package_quantity must be > 0");
    }

    const price = Number(pick(row, "price"));
    if (!Number.isFinite(price) || price < 0) {
      throw rowError(label, "price must be >= 0");
    }

    const unitValue = pick(row, "unit", "unitId");
    const unit = /^\d+$/.test(unitValue)
      ? unitById.get(Number(unitValue))
      : unitByAlias.get(unitValue.toLowerCase());
    if (unitValue && !unit) {
      throw rowError(label, `unknown unit "${unitValue}"`);
    }
    const resolvedUnit = unit ?? ingredient.unit;
    if (resolvedUnit.unitType !== ingredient.unit.unitType) {
      throw rowError(
        label,
        `"${resolvedUnit.abbreviation}" is not compatible with ${ingredient.name}`,
      );
    }

    const key = offerKey({
      supplierId: supplier.id,
      ingredientId: ingredient.id,
      packageQuantity,
      unitId: resolvedUnit.id,
      price,
    });
    if (seenOffers.has(key)) {
      skipped++;
      return;
    }
    seenOffers.add(key);

    pendingOffers.push({
      supplierId: supplier.id,
      ingredientId: ingredient.id,
      packageQuantity,
      unitId: resolvedUnit.id,
      price,
    });
  });

  const itemBySupplier = new Map<number, SupplierImportItem>();
  const values: SupplierImportItem[] = [];
  for (const offer of pendingOffers) {
    let item = itemBySupplier.get(offer.supplierId);
    if (!item) {
      item = { id: offer.supplierId, offers: [] };
      itemBySupplier.set(offer.supplierId, item);
      values.push(item);
    }
    const offerPayload: SupplierImportOffer = {
      ingredientId: offer.ingredientId,
      packageQuantity: offer.packageQuantity,
      unitId: offer.unitId ?? 0,
      price: offer.price,
    };
    (item.offers ??= []).push(offerPayload);
  }

  if (values.length > 0) {
    await createSupplier(values);
  }

  return `${pendingOffers.length} offer(s) imported, ${skipped} skipped (duplicates).`;
}

async function importRecipes(sources: ImportSource[]): Promise<string> {
  const recipes = rowsOf(sources, "recipes:recipes");
  const steps = rowsOf(sources, "recipes:steps");
  const ingredients = rowsOf(sources, "recipes:ingredients");

  const rows: RecipeImportRows = {
    recipes: recipes.rows,
    steps: steps.rows,
    ingredients: ingredients.rows,
  };

  const [existing, ingredientCatalog, units] = await Promise.all([
    listRecipes(),
    listIngredients(),
    listUnits(),
  ]);

  const { drafts, skipped } = buildRecipeImports(rows, {
    recipes: existing,
    ingredients: ingredientCatalog,
    units,
    labels: {
      recipes: recipes.label,
      steps: steps.label,
      ingredients: ingredients.label,
    },
  });

  const values = drafts.map((draft) => ({
    name: draft.create.name,
    description: draft.create.description,
    servingSize: draft.create.servingSize,
    level: draft.create.level,
    tags: draft.create.tags,
    ingredients: draft.create.ingredients,
    steps: draft.fullSteps.map(({ step, subRecipeName }) =>
      step.type === "subrecipe"
        ? {
            type: "subrecipe" as const,
            subRecipeName: subRecipeName ?? "",
            durationMin: step.durationMin,
            notes: step.notes,
          }
        : {
            type: "instruction" as const,
            instruction: step.instruction,
            durationMin: step.durationMin,
            notes: step.notes,
          },
    ),
  }));

  const result =
    values.length > 0
      ? await createRecipe(values)
      : { imported: 0, skipped };

  return `${result.imported} recipe(s) imported, ${skipped} skipped (duplicates).`;
}

async function importProducts(sources: ImportSource[]): Promise<string> {
  const products = rowsOf(sources, "products:products");
  const items = rowsOf(sources, "products:items");

  const rows: ProductImportRows = {
    products: products.rows,
    items: items.rows,
  };

  const [recipes, ingredients, units] = await Promise.all([
    listRecipes(),
    listIngredients(),
    listUnits(),
  ]);

  const result = await runProductImport(rows, {
    recipes,
    ingredients,
    units,
    labels: {
      products: products.label,
      items: items.label,
    },
  });

  return `${result.imported} imported, ${result.updated} updated, ${result.skipped} omitted (no changes).`;
}

const CARD_IMPORTERS: Record<
  DataCardId,
  (sources: ImportSource[]) => Promise<string>
> = {
  ingredients: importIngredients,
  suppliers: importSuppliers,
  inventory: importInventory,
  recipes: importRecipes,
  products: importProducts,
};

/**
 * Runs the import of each involved card, in dependency order (ingredients
 * before inventory, recipes before products). One failing card does not stop
 * the others; its error becomes the report entry detail.
 */
export async function executeImport(
  sources: ImportSource[],
): Promise<ImportReportEntry[]> {
  const report: ImportReportEntry[] = [];
  const involved = new Set(getInvolvedCardIds(sources));

  for (const cardId of CARD_ORDER) {
    if (!involved.has(cardId)) continue;

    const card = getCard(cardId);
    try {
      const missing = getMissingRequiredCategories(sources).filter(
        (entry) => entry.card.id === cardId,
      );
      if (missing.length > 0) {
        throw new Error(
          `Missing required files: ${missing
            .map((entry) => entry.category.label)
            .join(", ")}.`,
        );
      }

      const detail = await CARD_IMPORTERS[cardId](sources);
      report.push({
        item: card.title,
        category: cardId,
        ok: true,
        detail,
      });
    } catch (err) {
      console.error(err);
      report.push({
        item: card.title,
        category: cardId,
        ok: false,
        detail: formatImportError(err, FALLBACK_ERRORS[cardId]),
      });
    }
  }

  return report;
}
