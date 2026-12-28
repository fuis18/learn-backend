import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/utils";
import type { Supplier } from "@/features/suppliers/types/suppliers.types";
import SuppliersImportDialog from "./SuppliersImportDialog";
import * as suppliersApi from "@/features/suppliers/api/suppliers.api";

vi.mock("@/features/suppliers/api/suppliers.api", () => ({
  listSuppliers: vi.fn(),
  getSupplier: vi.fn(),
  createSupplier: vi.fn(),
  updateSupplier: vi.fn(),
  deleteSupplier: vi.fn(),
}));

const distributor: Supplier = {
  id: 9,
  name: "Distribuidora Lima",
  contact_email: "pedidos@distribuidora.test",
  phone: "",
};

function csvFile(text: string, name: string): File {
  return new File([text], name, { type: "text/csv" });
}

async function openDialogWith(inputId: string, file: File) {
  const browser = userEvent.setup();
  renderWithProviders(
    <SuppliersImportDialog
      trigger={<button type="button">Open import</button>}
    />,
  );
  await browser.click(await screen.findByText("Open import"));
  expect(await screen.findByText("Import suppliers")).toBeInTheDocument();

  const input = document.querySelector<HTMLInputElement>(`#${inputId}`);
  expect(input).not.toBeNull();
  fireEvent.change(input!, { target: { files: [file] } });

  return screen.getByRole("button", { name: "Import" });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(suppliersApi.listSuppliers).mockResolvedValue([distributor]);
  vi.mocked(suppliersApi.createSupplier).mockImplementation(async (values) => ({
    imported: Array.isArray(values) ? values.length : 1,
    skipped: 0,
  }));
});

describe("SuppliersImportDialog", () => {
  it("stays disabled until the suppliers file is selected", async () => {
    const browser = userEvent.setup();
    renderWithProviders(
      <SuppliersImportDialog
        trigger={<button type="button">Open import</button>}
      />,
    );

    await browser.click(await screen.findByText("Open import"));
    expect(await screen.findByText("Import suppliers")).toBeInTheDocument();

    expect(
      screen.getByRole("button", { name: "Import" }),
    ).toBeDisabled();

    fireEvent.change(
      document.querySelector<HTMLInputElement>("#suppliers-file-input")!,
      { target: { files: [csvFile("name,contact_email", "suppliers.csv")] } },
    );

    expect(
      screen.getByRole("button", { name: "Import" }),
    ).toBeEnabled();
  });

  it("imports the suppliers, skipping duplicates", async () => {
    const importButton = await openDialogWith(
      "suppliers-file-input",
      csvFile(
        [
          "name,contact_email,phone",
          "Molino Andino,VENTAS@molino.test,555-0101",
          "Distribuidora Lima,pedidos@distribuidora.test,",
        ].join("\n"),
        "suppliers.csv",
      ),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText("Import complete")).toBeInTheDocument();
    expect(
      screen.getByText("1 supplier(s) imported, 1 skipped (duplicates)."),
    ).toBeInTheDocument();

    expect(suppliersApi.createSupplier).toHaveBeenCalledTimes(1);
    expect(suppliersApi.createSupplier).toHaveBeenCalledWith([
      {
        name: "Molino Andino",
        contact_email: "VENTAS@molino.test",
        phone: "555-0101",
      },
    ]);
  });

  it("creates no supplier when a row is invalid", async () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const importButton = await openDialogWith(
      "suppliers-file-input",
      csvFile("name,contact_email\n,ventas@molino.test\n", "suppliers.csv"),
    );

    await userEvent.click(importButton);

    expect(await screen.findByText(/Row 1 \(suppliers\.csv\)/)).toBeInTheDocument();
    expect(suppliersApi.createSupplier).not.toHaveBeenCalled();
    expect(errorSpy).toHaveBeenCalled();
  });
});
