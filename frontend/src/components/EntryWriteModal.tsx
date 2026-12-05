import { Alert, Button, Group, Modal, Stack, TextInput } from "@mantine/core";
import { useAppStore } from "../store/appStore";
import { formatAddress } from "../format";
import { useEntryWriteModal } from "./useEntryWriteModal";
import { WriteConfirmModal } from "./WriteConfirmModal";

interface EntryWriteModalProps {
  entry: string;
  kind: string;
  address: number;
  unit: string;
  onClose: () => void;
}

/** Asks for a value for one Entry, then sends it through the Write confirmation. */
export function EntryWriteModal({
  entry,
  kind,
  address,
  unit,
  onClose,
}: EntryWriteModalProps) {
  const host = useAppStore((s) => s.host);
  const port = useAppStore((s) => s.port);
  const unitId = useAppStore((s) => s.unit);
  const {
    text,
    setText,
    preview,
    error,
    busy,
    handlePreview,
    handleConfirm,
    handleCancelConfirm,
  } = useEntryWriteModal(entry, onClose);

  return (
    <>
      <Modal
        opened={!preview}
        onClose={onClose}
        title={`Write ${entry}`}
        centered
      >
        <Stack>
          <TextInput
            label={`New value${unit ? ` (${unit})` : ""}`}
            description={
              kind === "co" ? "1 or 0" : "Engineering value, or an enum label"
            }
            value={text}
            onChange={(e) => setText(e.currentTarget.value)}
            onKeyDown={(e) => (e.key === "Enter" ? handlePreview() : null)}
            data-autofocus
          />
          {error ? <Alert color="red">{error}</Alert> : null}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>
              Cancel
            </Button>
            <Button onClick={handlePreview} disabled={text.trim() === ""}>
              Review write
            </Button>
          </Group>
        </Stack>
      </Modal>
      <WriteConfirmModal
        opened={preview !== null}
        rows={[
          { label: "Device", value: `${host}:${port} unit ${unitId}` },
          {
            label: "Entry",
            value: `${entry} (${formatAddress(kind, address)})`,
          },
          { label: "Value", value: preview?.ReadBack ?? text },
        ]}
        words={preview?.Words ?? []}
        busy={busy}
        onConfirm={handleConfirm}
        onCancel={handleCancelConfirm}
      />
    </>
  );
}
