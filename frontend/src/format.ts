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

/** Highest Modbus protocol address. */
export const MAX_ADDRESS = 65535;

/**
 * Reads an address typed as decimal ("33") or 0x hex ("0x21"). Returns the
 * number and the base it was typed in, "" for an empty field, or an error.
 */
export function parseAddress(
  text: string,
): { value: number; base: "dec" | "hex" } | { value: "" } | { error: string } {
  const t = text.trim();
  if (t === "") return { value: "" };
  let n: number;
  let base: "dec" | "hex";
  if (/^0x/i.test(t)) {
    if (!/^0x[0-9a-f]+$/i.test(t)) return { error: "Not a hex number" };
    n = parseInt(t.slice(2), 16);
    base = "hex";
  } else {
    if (!/^\d+$/.test(t)) return { error: "Not a number (use 0x for hex)" };
    n = parseInt(t, 10);
    base = "dec";
  }
  if (n > MAX_ADDRESS) return { error: `Over ${MAX_ADDRESS} (0xFFFF)` };
  return { value: n, base };
}

/** "33 (0x0021)": an address in both bases, for confirmations and toasts. */
export function bothBases(n: number): string {
  return `${n} (${hexAddress(n)})`;
}

/** An address as 0x-prefixed, 4-digit hex: 33 → "0x0021". */
export function hexAddress(n: number): string {
  return "0x" + n.toString(16).toUpperCase().padStart(4, "0");
}
