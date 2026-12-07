import { Alert, Button, Group, Modal, Stack, Table, Text } from "@mantine/core";
import { formatWords } from "../format";

/** One labelled row in the Write confirmation. */
export interface ConfirmRow {
  label: string;
  value: string;
}

interface WriteConfirmModalProps {
  opened: boolean;
  rows: ConfirmRow[];
  words: number[];
  warning?: string;
  refusal?: string;
  busy: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

/**
 * The Write confirmation: every write passes through it, naming the device,
 * the target, the value and the raw words that will be sent. A refusal
 * replaces the Write button so a refused write cannot be sent from here.
 */
export function WriteConfirmModal({
  opened,
  rows,
  words,
  warning,
  refusal,
  busy,
  onConfirm,
  onCancel,
}: WriteConfirmModalProps) {
  return (
    <Modal opened={opened} onClose={onCancel} title="Confirm write" centered>
      <Stack>
        <Table withRowBorders={false}>
          <Table.Tbody>
            {rows.map((r) => (
              <Table.Tr key={r.label}>
                <Table.Td>
                  <Text c="dimmed">{r.label}</Text>
                </Table.Td>
                <Table.Td>
                  <Text fw={500}>{r.value}</Text>
                </Table.Td>
              </Table.Tr>
            ))}
            <Table.Tr>
              <Table.Td>
                <Text c="dimmed">Raw words</Text>
              </Table.Td>
              <Table.Td>
                <Text ff="monospace">{formatWords(words)}</Text>
              </Table.Td>
            </Table.Tr>
          </Table.Tbody>
        </Table>
        {warning ? (
          <Alert color="yellow" title="Check this">
            {warning}
          </Alert>
        ) : null}
        {refusal ? (
          <Alert color="red" title="Refused">
            {refusal}
          </Alert>
        ) : null}
        <Group justify="flex-end">
          <Button variant="default" onClick={onCancel}>
            Cancel
          </Button>
          {refusal ? null : (
            <Button color="red" loading={busy} onClick={onConfirm}>
              Write
            </Button>
          )}
        </Group>
      </Stack>
    </Modal>
  );
}
