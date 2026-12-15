import { ButtonGroup } from "@/components/ui/button-group";
import { Button } from "@/components/ui/button";
import IngredientDialog from "./IngredientDialog";
import IngredientImportDialog from "./IngredientImportDialog";
import IngredientsExportDialog from "./IngredientsExportDialog";
import type { Ingredient } from "../types/ingredients.types";
import type { Inventory } from "@/features/inventory/types/inventory.types";

interface IngredientsOptionsProps {
  data: Ingredient[];
  /** The presentations catalog: the import skips the ones already there. */
  inventory: Inventory[];
  loadIngredients: () => Promise<void>;
}

const IngredientsOptions = ({
  data,
  inventory,
  loadIngredients,
}: IngredientsOptionsProps) => {
  return (
    <ButtonGroup orientation="vertical" className="h-fit">
      <IngredientDialog />

      <IngredientImportDialog
        currentData={data}
        inventory={inventory}
        onImportSuccess={loadIngredients}
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Import
          </Button>
        }
      />

      <IngredientsExportDialog
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Export
          </Button>
        }
      />
    </ButtonGroup>
  );
};

export default IngredientsOptions;
