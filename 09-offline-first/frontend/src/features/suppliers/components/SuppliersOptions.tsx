import { ButtonGroup } from "@/components/ui/button-group";
import SupplierDialog from "./SupplierDialog";

/**
 * The action column of the suppliers page: create a supplier. Imports and
 * exports live in the admin's /data page.
 */
const SuppliersOptions = () => {
  return (
    // h-fit keeps the group from stretching to the table's height (grid
    // items align-self: stretch by default).
    <ButtonGroup orientation="vertical" className="h-fit">
      <SupplierDialog />
    </ButtonGroup>
  );
};

export default SuppliersOptions;
