import { ButtonGroup } from "@/components/ui/button-group";
import { Button } from "@/components/ui/button";
import SupplierDialog from "./SupplierDialog";
import SuppliersImportDialog from "./SuppliersImportDialog";
import SuppliersExportDialog from "./SuppliersExportDialog";

/**
 * The action column of the suppliers page: create a supplier, import the
 * catalog and export it again, stacked as one vertical button group. Both
 * dialogs invalidate their own queries (suppliers, inventory and the
 * catalogs the offers reprice), so they need no data from the page.
 */
const SuppliersOptions = () => {
  return (
    // h-fit keeps the group from stretching to the table's height (grid
    // items align-self: stretch by default).
    <ButtonGroup orientation="vertical" className="h-fit">
      <SupplierDialog />

      <SuppliersImportDialog
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Import
          </Button>
        }
      />

      <SuppliersExportDialog
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Export
          </Button>
        }
      />
    </ButtonGroup>
  );
};

export default SuppliersOptions;
