import {
  ActionIcon,
  Button,
  Group,
  NumberInput,
  Select,
  Switch,
  Tooltip,
} from "@mantine/core";
import { IconArrowUp } from "@tabler/icons-react";
import { AddressInput } from "./AddressInput";
import { TypeSelector } from "./TypeSelector";
import { useAppStore } from "../store/appStore";
import { hexAddress } from "../format";
import { useWriteTable } from "./useWriteTable";
import { WriteConfirmModal } from "./WriteConfirmModal";

function unmappedWarning(addresses: number[]): string | undefined {
  if (addresses.length === 0) return undefined;
  return `No Map Entry covers ${addresses.length === 1 ? "address" : "addresses"} ${addresses.join(", ")}. Make sure this is the register you mean.`;
}

/** A raw write to an exact address, checked against the Map and confirmed. */
export function WriteTable() {
  const writesEnabled = useAppStore((s) => s.writesEnabled);
  const host = useAppStore((s) => s.host);
  const port = useAppStore((s) => s.port);
  const unit = useAppStore((s) => s.unit);
  const {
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
  } = useWriteTable();

  return (
    <Group>
      <AddressInput placeholder="Register (33 or 0x21)" onChange={setAddress} />
      {regType === "Holding Register" ? (
        <NumberInput
          value={value}
          placeholder="Value"
          size="xs"
          onChange={setValue}
        />
      ) : (
        <Switch
          checked={Number(value) > 0}
          onChange={(e) => setValue(e.currentTarget.checked ? 1 : 0)}
          aria-label="Coil value"
        />
      )}
      {regType === "Holding Register" ? (
        <TypeSelector v={dataType} updateType={setDataType}>
          <Button variant="default" radius="xs" size="xs" p="2px">
            {dataType}
          </Button>
        </TypeSelector>
      ) : null}
      <Select
        data={["Holding Register", "Coil"]}
        size="xs"
        radius="xs"
        onChange={(v) => setRegType(v ?? "Holding Register")}
        value={regType}
        allowDeselect={false}
        aria-label="Register type"
      />
      <Tooltip
        label={
          writesEnabled ? "Review and write" : "Read-only: enable writes first"
        }
      >
        <ActionIcon
          variant="default"
          onClick={handleReview}
          disabled={!writesEnabled}
          aria-label="Write"
        >
          <IconArrowUp />
        </ActionIcon>
      </Tooltip>
      <WriteConfirmModal
        opened={pending !== null}
        rows={[
          { label: "Device", value: `${host}:${port} unit ${unit}` },
          {
            label: "Target",
            value:
              address === ""
                ? regType
                : `${regType} ${address} (${hexAddress(address)})`,
          },
          {
            label: "Map Entries",
            value: pending?.check.Entries?.join(", ") || "none",
          },
          {
            label: "Value",
            value: `${value} (${regType === "Coil" ? "coil" : dataType})`,
          },
        ]}
        words={pending?.words ?? []}
        warning={unmappedWarning(pending?.check.Unmapped ?? [])}
        refusal={pending?.check.Refused ? pending.check.Reason : undefined}
        busy={busy}
        onConfirm={handleConfirm}
        onCancel={handleCancel}
      />
    </Group>
  );
}
