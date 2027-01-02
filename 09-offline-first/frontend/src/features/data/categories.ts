import { getFileExtension, normalizeName } from "@/lib/importFile";

export type DataCardId =
  | "ingredients"
  | "suppliers"
  | "inventory"
  | "recipes"
  | "products";

export type ImportFormat = "csv" | "excel";

export interface DataCategoryDef {
  /** Globally unique category id, e.g. "recipes:steps". */
  id: string;
  /** Category key inside its card, e.g. "steps". */
  key: string;
  cardId: DataCardId;
  label: string;
  required: boolean;
  /** Expected CSV file name shown under the per-category file input. */
  fileHint: string;
  /** Normalized file stems that match this category (without extension). */
  fileAliases: string[];
  /** Normalized sheet names that match this category. */
  sheetAliases: string[];
}

export interface DataCardDef {
  id: DataCardId;
  title: string;
  description: string;
  /** Expected Excel sheet names shown in the format option. */
  sheetHints: string[];
  categories: DataCategoryDef[];
}

export const DATA_CARDS: DataCardDef[] = [
  {
    id: "ingredients",
    title: "Ingredients",
    description: "Import or export the ingredient catalog and its stock.",
    sheetHints: ["Ingredients"],
    categories: [
      {
        id: "ingredients:ingredients",
        key: "ingredients",
        cardId: "ingredients",
        label: "Ingredients",
        required: true,
        fileHint: "ingredients.csv",
        fileAliases: ["ingredients", "ingredient", "ingredientes", "ingrediente"],
        sheetAliases: ["ingredients", "ingredient", "ingredientes", "ingrediente"],
      },
    ],
  },
  {
    id: "suppliers",
    title: "Suppliers",
    description: "Import or export the supplier catalog.",
    sheetHints: ["Suppliers"],
    categories: [
      {
        id: "suppliers:suppliers",
        key: "suppliers",
        cardId: "suppliers",
        label: "Suppliers",
        required: true,
        fileHint: "suppliers.csv",
        fileAliases: ["suppliers", "supplier", "proveedores", "proveedor"],
        sheetAliases: ["suppliers", "supplier", "proveedores", "proveedor"],
      },
    ],
  },
  {
    id: "inventory",
    title: "Inventory",
    description:
      "Import or export the purchase offers suppliers have for each ingredient.",
    sheetHints: ["Inventory"],
    categories: [
      {
        id: "inventory:inventory",
        key: "inventory",
        cardId: "inventory",
        label: "Inventory",
        required: true,
        fileHint: "inventory.csv",
        fileAliases: ["inventory", "inventario", "offers", "inventory_offers"],
        sheetAliases: ["inventory", "inventario", "offers", "inventory_offers"],
      },
    ],
  },
  {
    id: "recipes",
    title: "Recipes",
    description: "Import or export recipes with their ingredients and steps.",
    sheetHints: ["Recipes", "Steps", "Ingredients"],
    categories: [
      {
        id: "recipes:recipes",
        key: "recipes",
        cardId: "recipes",
        label: "Recipes",
        required: true,
        fileHint: "recipes.csv",
        fileAliases: ["recipes", "recipe", "recetas", "receta"],
        sheetAliases: ["recipes", "recipe", "recetas", "receta"],
      },
      {
        id: "recipes:steps",
        key: "steps",
        cardId: "recipes",
        label: "Steps",
        required: true,
        fileHint: "recipe_steps.csv",
        fileAliases: ["recipe_steps", "recipeSteps", "recipesteps", "steps"],
        sheetAliases: ["steps", "recipe_steps", "recipeSteps", "recipesteps"],
      },
      {
        id: "recipes:ingredients",
        key: "ingredients",
        cardId: "recipes",
        label: "Recipe ingredients",
        required: true,
        fileHint: "recipe_ingredients.csv",
        fileAliases: [
          "recipe_ingredients",
          "recipeIngredients",
          "recipeingredients",
        ],
        sheetAliases: [
          "ingredients",
          "recipe_ingredients",
          "recipeIngredients",
          "recipeingredients",
        ],
      },
    ],
  },
  {
    id: "products",
    title: "Products",
    description:
      "Import or export products with their recipe and ingredient items.",
    sheetHints: ["Products", "ProductItems"],
    categories: [
      {
        id: "products:products",
        key: "products",
        cardId: "products",
        label: "Products",
        required: true,
        fileHint: "products.csv",
        fileAliases: ["products", "product", "productos", "producto"],
        sheetAliases: ["products", "product", "productos", "producto"],
      },
      {
        id: "products:items",
        key: "items",
        cardId: "products",
        label: "Product items",
        required: true,
        fileHint: "products_items.csv",
        fileAliases: ["products_items", "productsItems", "productitems"],
        sheetAliases: ["productitems", "product_items", "items", "item"],
      },
    ],
  },
];

export const DATA_CATEGORIES: DataCategoryDef[] = DATA_CARDS.flatMap(
  (card) => card.categories,
);

export const getCard = (id: DataCardId): DataCardDef =>
  DATA_CARDS.find((card) => card.id === id) as DataCardDef;

export const getCategory = (id: string): DataCategoryDef | undefined =>
  DATA_CATEGORIES.find((category) => category.id === id);

export const getFileStem = (fileName: string): string => {
  const ext = getFileExtension(fileName);
  return ext ? fileName.slice(0, -ext.length) : fileName;
};

const matches = (aliases: string[], value: string) => {
  const key = normalizeName(value);
  return aliases.some((alias) => normalizeName(alias) === key);
};

/** Finds the category a CSV file belongs to by its file name. */
export function findCategoryByFile(fileName: string): DataCategoryDef | undefined {
  const stem = getFileStem(fileName);
  return DATA_CATEGORIES.find((category) => matches(category.fileAliases, stem));
}

/** Finds the category an Excel sheet belongs to by its sheet name. */
export function findCategoryBySheet(
  sheetName: string,
): DataCategoryDef | undefined {
  const exact = DATA_CATEGORIES.find((category) =>
    matches(category.sheetAliases, sheetName),
  );
  if (exact) return exact;

  // Older combined exports renamed a colliding sheet to
  // `${cardId} ${sheetName}` ("recipes Ingredients"), which matches no alias.
  // Strip the card prefix and match the rest against that same card's
  // categories, so those files still import without being re-exported.
  const key = normalizeName(sheetName);
  for (const card of DATA_CARDS) {
    const prefix = normalizeName(card.id);
    if (!key.startsWith(prefix)) continue;
    const remainder = key.slice(prefix.length);
    if (!remainder) continue;
    const found = card.categories.find((category) =>
      category.sheetAliases.some((alias) => normalizeName(alias) === remainder),
    );
    if (found) return found;
  }
  return undefined;
}
