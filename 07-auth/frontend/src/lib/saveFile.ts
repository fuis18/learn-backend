interface SaveFileOptions {
  defaultName: string;
  filters: { name: string; extensions: string[] }[];
  content: Uint8Array<ArrayBuffer>;
}

const MIME_TYPES: Record<string, string> = {
  csv: "text/csv;charset=utf-8",
  xlsx: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
  ods: "application/vnd.oasis.opendocument.spreadsheet",
};

export async function saveFileAs(
  options: SaveFileOptions,
): Promise<string | null> {
  const extension = options.defaultName.split(".").pop()?.toLowerCase() ?? "";
  const url = URL.createObjectURL(
    new Blob([options.content], { type: MIME_TYPES[extension] }),
  );

  const link = document.createElement("a");
  link.href = url;
  link.download = options.defaultName;
  link.click();

  setTimeout(() => URL.revokeObjectURL(url), 1000);

  return options.defaultName;
}
