import { useState } from "react";
import type { Registry } from "../types/registry.types";
import AlertDialog from "@/components/AlertDialog";
import RegistryTable from "./RegistryTable";
import RegistryOptions from "./RegistryOptions";
import RegistryDialog from "./RegistryDialog.tsx";
import { CURRENCY_FORMATTERS } from "@/config";
import { useRegistryState } from "../hooks/useRegistryState";
import { useRegistryActions } from "../hooks/useRegistryActions";
import useRegistryFocus from "../hooks/useRegistryFocus";
import { useSubmitRegistry } from "../hooks/useSubmitRegistry";

const totalFormatter = CURRENCY_FORMATTERS.USD;

const RegistryPage = () => {
  const { data, setData, total } = useRegistryState();
  const focus = useRegistryFocus();
  const { addRow, deleteRows, updateCell, updateRow, upsertProduct } =
    useRegistryActions(setData, focus);
  const {
    submit,
    successOpen,
    lastTotal,
    lastDate,
    closeSuccess,
    submitTick,
    errorAlert,
    closeError,
  } = useSubmitRegistry({
    data,
    total,
    setData,
    focus,
  });

  const [selectedRows, setSelectedRows] = useState<Registry[]>([]);

  return (
    <main className="container-options RegistryPage-container">
      <div className="RegistryPage-left">
        <div className="RegistryPage-tableScroll">
          <RegistryTable
            data={data}
            meta={{
              updateCell,
              updateRow,
              addRow,
              focus,
              upsertProduct,
              submit,
              submitTick,
            }}
            onSelectionChange={setSelectedRows}
          />
        </div>

        <div className="RegistryPage-totalBar flex justify-end items-center py-2">
          <span className="mr-4 font-bold">
            Total: {totalFormatter.format(total)}
          </span>
        </div>
      </div>

      <RegistryOptions
        onSubmit={submit}
        onDelete={() => deleteRows(selectedRows)}
        disableDelete={selectedRows.length === 0}
        preference={focus.preference}
        onPreferenceChange={focus.setPreference}
      />

      <RegistryDialog
        open={successOpen}
        total={lastTotal}
        date={lastDate}
        onClose={closeSuccess}
      />

      <AlertDialog
        open={errorAlert.open}
        onOpenChange={(next) => {
          if (!next) closeError();
        }}
        variant={errorAlert.variant}
        title={errorAlert.title}
        description={errorAlert.description}
      />
    </main>
  );
};

export default RegistryPage;
