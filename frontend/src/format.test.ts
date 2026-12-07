import { describe, expect, it } from "vitest";
import { bothBases, hexAddress, parseAddress } from "./format";

describe("parseAddress", () => {
  it.each([
    ["", { value: "" }],
    ["33", { value: 33, base: "dec" }],
    ["0", { value: 0, base: "dec" }],
    ["65535", { value: 65535, base: "dec" }],
    ["0x21", { value: 33, base: "hex" }],
    ["0X21", { value: 33, base: "hex" }],
    [" 0xffff ", { value: 65535, base: "hex" }],
    ["0x0000", { value: 0, base: "hex" }],
  ])("reads %j", (text, want) => {
    expect(parseAddress(text)).toEqual(want);
  });

  it.each([
    ["65536", "Over 65535 (0xFFFF)"],
    ["0x10000", "Over 65535 (0xFFFF)"],
    ["0x", "Not a hex number"],
    ["0xG1", "Not a hex number"],
    // A trailing junk character must not be dropped: parseInt alone reads
    // "0x21z" as 33, which could send a write to the wrong register.
    ["0x21z", "Not a hex number"],
    ["33a", "Not a number (use 0x for hex)"],
    ["-1", "Not a number (use 0x for hex)"],
    ["1.5", "Not a number (use 0x for hex)"],
    ["abc", "Not a number (use 0x for hex)"],
  ])("rejects %j", (text, error) => {
    expect(parseAddress(text)).toEqual({ error });
  });
});

describe("hexAddress", () => {
  it.each([
    [0, "0x0000"],
    [33, "0x0021"],
    [65535, "0xFFFF"],
  ])("formats %i as %s", (n, want) => {
    expect(hexAddress(n)).toBe(want);
  });

  it("bothBases shows decimal then hex", () => {
    expect(bothBases(33)).toBe("33 (0x0021)");
  });
});
