import { useState } from "react";
import type { Registry } from "../types/registry.types";
import RegistryTable from "./RegistryTable";
import RegistryOptions from "./RegistryOptions";
import RegistryDialog from "./RegistryDialog.tsx";
import { CURRENCY_FORMATTERS } from "@/config";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { getErrorMessage } from "@/lib/errors";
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
  const { alert, show, hide } = useAlert();

  // One place to surface every failure of the page (submit + product lookups)
  // so nothing is silently swallowed.
  const reportError = (error: unknown, fallback = "Something went wrong.") =>
    show({
      variant: "error",
      title: "Operation failed",
      description: getErrorMessage(error, fallback),
    });

  const {
    submit,
    successOpen,
    lastTotal,
    lastDate,
    closeSuccess,
    isSubmitting,
    submitTick,
  } = useSubmitRegistry({
    data,
    total,
    setData,
    focus,
    onError: reportError,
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
              reportError: (error) => reportError(error),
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
        isSubmitting={isSubmitting}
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
        open={alert.open}
        onOpenChange={(next) => {
          if (!next) hide();
        }}
        variant={alert.variant}
        title={alert.title}
        description={alert.description}
        actionLabel="Close"
      />
    </main>
  );
};

export default RegistryPage;
