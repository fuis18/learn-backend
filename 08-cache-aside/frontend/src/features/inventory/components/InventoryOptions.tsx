import { ButtonGroup } from "@/components/ui/button-group";
import InventoryDialog from "./InventoryDialog";
import { Button } from "@/components/ui/button";
import InventoryImportDialog from "./InventoryImportDialog";
import InventoryExportDialog from "./InventoryExportDialog";
import type { Inventory } from "../types/inventory.types";

interface InventoryOptionsProps {
  data: Inventory[];
  loadInventory: () => Promise<void>;
}

const InventoryOptions = ({ data, loadInventory }: InventoryOptionsProps) => {
  return (
    <ButtonGroup orientation="vertical" className="h-fit">
      <InventoryDialog />

      <InventoryImportDialog
        currentData={data}
        onImportSuccess={loadInventory}
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Import
          </Button>
        }
      />

      <InventoryExportDialog
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Export
          </Button>
        }
      />
    </ButtonGroup>
  );
};

export default InventoryOptions;
