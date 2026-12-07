import { TextInput } from "@mantine/core";
import { useState } from "react";
import { hexAddress, parseAddress } from "../format";

type Props = {
  label?: string;
  placeholder?: string;
  /** Called with the parsed address, or "" when empty or invalid. */
  onChange: (value: number | "") => void;
};

/**
 * An address field that takes decimal or 0x hex and shows the same address
 * in the other base underneath: "33" shows "= 0x0021", "0x21" shows "= 33".
 *
 * The field keeps its own text, so a parent can't clear or set it; remount it
 * with a new key if that is ever needed.
 */
export function AddressInput({ label, placeholder, onChange }: Props) {
  const [text, setText] = useState("");
  const parsed = parseAddress(text);

  let description: string | undefined;
  if ("base" in parsed) {
    description =
      parsed.base === "hex"
        ? `= ${parsed.value}`
        : `= ${hexAddress(parsed.value)}`;
  }

  return (
    <TextInput
      label={label}
      placeholder={placeholder}
      size="xs"
      radius="xs"
      value={text}
      description={description}
      inputWrapperOrder={["label", "input", "description", "error"]}
      error={"error" in parsed ? parsed.error : undefined}
      onChange={(e) => {
        const next = e.currentTarget.value;
        setText(next);
        const p = parseAddress(next);
        onChange("value" in p ? p.value : "");
      }}
    />
  );
}
