/** Raw register words as 0x-prefixed, 4-digit hex, space separated. */
export function formatWords(words: number[] | null | undefined): string {
  if (!words || words.length === 0) return "—";
  return words
    .map((w) => "0x" + w.toString(16).toUpperCase().padStart(4, "0"))
    .join(" ");
}

const KIND_LABEL: Record<string, string> = {
  hr: "HR",
  ir: "IR",
  co: "Coil",
  di: "DI",
};

/** "HR 33", "Coil 0": an Entry's kind and 0-based protocol address. */
export function formatAddress(kind: string, address: number): string {
  return `${KIND_LABEL[kind] ?? kind} ${address}`;
}

/** Refresh rates a View or Address group can poll at, in milliseconds. */
export const RATES: Record<string, number> = {
  None: 0,
  "1s": 1000,
  "2s": 2000,
  "5s": 5000,
  "10s": 10000,
  "30s": 30000,
};

/** A rejected Wails call's error as text. */
export function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
