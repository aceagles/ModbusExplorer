import { useState } from "react";
import { notifications } from "@mantine/notifications";
import { CheckRawWrite, Write } from "../../wailsjs/go/main/App";
import { main } from "../../wailsjs/go/models";
import { dataTypes } from "./ReadTable";
import { bothBases, errorText } from "../format";

/** Encodes a typed value as the raw words an Address-group write sends. */
function encode(regType: string, dataType: dataTypes, value: number): number[] {
  if (regType === "Coil") return [value > 0 ? 1 : 0];
  switch (dataType) {
    case dataTypes.I16:
      return [value & 0xffff];
    case dataTypes.U32:
    case dataTypes.I32:
      return [(value >> 16) & 0xffff, value & 0xffff];
    case dataTypes.F32: {
      const words = new Uint16Array(new Float32Array([value]).buffer);
      // High word first, matching how Address groups decode F32.
      return Array.from(words).reverse();
    }
    default:
      return [value & 0xffff];
  }
}

/**
 * A raw Address-group write: the backend checks it against the Map, then
 * the Write confirmation shows the raw words before anything is sent.
 */
export function useWriteTable() {
  const [dataType, setDataType] = useState<dataTypes>(dataTypes.U16);
  const [address, setAddress] = useState<number | "">("");
  const [value, setValue] = useState<number | string>(0);
  const [regType, setRegType] = useState<string>("Holding Register");
  const [pending, setPending] = useState<{
    words: number[];
    check: main.RawWriteCheck;
  } | null>(null);
  const [busy, setBusy] = useState(false);

  const handleReview = async () => {
    if (address === "") {
      notifications.show({
        color: "red",
        title: "Write",
        message: "Set an address.",
      });
      return;
    }
    const words = encode(regType, dataType, Number(value));
    try {
      const check = await CheckRawWrite(regType, Number(address), words.length);
      setPending({ words, check });
    } catch (err) {
      notifications.show({
        color: "red",
        title: "Write",
        message: errorText(err),
      });
    }
  };

  const handleConfirm = async () => {
    if (!pending) return;
    setBusy(true);
    try {
      await Write(regType, Number(address), pending.words);
      notifications.show({
        title: "Written",
        message: address === "" ? regType : `${regType} ${bothBases(address)}`,
      });
      setPending(null);
    } catch (err) {
      notifications.show({
        color: "red",
        title: "Write failed",
        message: errorText(err),
        autoClose: 20000,
      });
    } finally {
      setBusy(false);
    }
  };

  const handleCancel = () => setPending(null);

  return {
    dataType,
    setDataType,
    address,
    setAddress,
    value,
    setValue,
    regType,
    setRegType,
    pending,
    busy,
    handleReview,
    handleConfirm,
    handleCancel,
  };
}
