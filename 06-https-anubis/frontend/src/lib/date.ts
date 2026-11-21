export function toPeruDay(date: string | Date): string {
  const d = typeof date === "string" ? new Date(date + "Z") : date;

  return d.toLocaleDateString("en-CA", {
    timeZone: "America/Lima",
  });
}

export function toPeruTime(date: string | Date): string {
  const d = typeof date === "string" ? new Date(date + "Z") : date;

  return d.toLocaleTimeString("es-PE", {
    timeZone: "America/Lima",
    hour: "2-digit",
    minute: "2-digit",
  });
}
