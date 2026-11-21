import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import type { FocusColumn } from "../types/focus.types";

interface Props {
  onSubmit: () => void;
  onDelete: () => void;
  disableDelete?: boolean;
  preference: FocusColumn;
  onPreferenceChange: (column: FocusColumn) => void;
}

const RegistryOptions = ({ onSubmit, onDelete, disableDelete }: Props) => {
  return (
    <div className="flex flex-col gap-2">
      <ButtonGroup orientation="vertical" className="h-fit">
        <Button variant="outline" onClick={onDelete} disabled={disableDelete}>
          Delete
        </Button>
        <Button onClick={onSubmit}>Send</Button>
      </ButtonGroup>
    </div>
  );
};

export default RegistryOptions;
