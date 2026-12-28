import type { ReactNode } from "react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import useIngredients from "@/features/ingredients/hooks/useIngredients";
import IngredientImportDialog from "./IngredientImportDialog";
import IngredientsExportDialog from "./IngredientsExportDialog";
import SuppliersImportDialog from "./SuppliersImportDialog";
import SuppliersExportDialog from "./SuppliersExportDialog";
import InventoryImportDialog from "./InventoryImportDialog";
import InventoryExportDialog from "./InventoryExportDialog";
import RecipesImportDialog from "./RecipesImportDialog";
import RecipesExportDialog from "./RecipesExportDialog";
import ProductImportDialog from "./ProductImportDialog";
import ProductExportDialog from "./ProductExportDialog";

interface DataSectionProps {
  title: string;
  description: string;
  children: ReactNode;
}

const DataSection = ({ title, description, children }: DataSectionProps) => (
  <Card>
    <CardHeader>
      <CardTitle>{title}</CardTitle>
      <CardDescription>{description}</CardDescription>
    </CardHeader>
    <CardContent>
      <div className="flex flex-wrap gap-2">{children}</div>
    </CardContent>
  </Card>
);

/**
 * DataPage is the admin's single place for imports and exports. Every
 * dialog lives in this feature, but the API calls and the parsing/export
 * logic stay in each catalog's own feature. The sales export is the only
 * exception: it stays on the sales page because it depends on the selected
 * date range.
 */
const DataPage = () => {
  const { ingredients } = useIngredients();

  return (
    <main>
      <div className="grid gap-4 md:grid-cols-2">
        <DataSection
          title="Ingredients"
          description="Import or export the ingredient catalog and its stock."
        >
          <IngredientImportDialog currentData={ingredients} />
          <IngredientsExportDialog />
        </DataSection>

        <DataSection
          title="Suppliers"
          description="Import or export the supplier catalog."
        >
          <SuppliersImportDialog />
          <SuppliersExportDialog />
        </DataSection>

        <DataSection
          title="Inventory"
          description="Import or export the purchase offers suppliers have for each ingredient."
        >
          <InventoryImportDialog />
          <InventoryExportDialog />
        </DataSection>

        <DataSection
          title="Recipes"
          description="Import or export recipes with their ingredients and steps."
        >
          <RecipesImportDialog />
          <RecipesExportDialog />
        </DataSection>

        <DataSection
          title="Products"
          description="Import or export products with their recipe and ingredient items."
        >
          <ProductImportDialog />
          <ProductExportDialog />
        </DataSection>
      </div>
    </main>
  );
};

export default DataPage;
