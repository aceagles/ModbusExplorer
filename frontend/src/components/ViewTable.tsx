import {
  ActionIcon,
  Button,
  Group,
  Paper,
  Select,
  Stack,
  Table,
  Text,
  TextInput,
  Tooltip,
} from "@mantine/core";
import { IconPencil, IconRefresh, IconX } from "@tabler/icons-react";
import { useAppStore, type View } from "../store/appStore";
import { formatAddress, formatWords, RATES } from "../format";
import { useViewTable } from "./useViewTable";
import { EntryWriteModal } from "./EntryWriteModal";

interface ViewTableProps {
  view: View;
}

/** One View: its Entries by name with engineering values, polled at its rate. */
export function ViewTable({ view }: ViewTableProps) {
  const writesEnabled = useAppStore((s) => s.writesEnabled);
  const removeView = useAppStore((s) => s.removeView);
  const {
    values,
    error,
    writing,
    setWriting,
    readNow,
    handleRemove,
    handleRate,
    handleTitle,
    handleWriteDone,
  } = useViewTable(view);

  return (
    <Paper withBorder p="sm">
      <Stack gap="xs">
        <Group justify="space-between">
          <TextInput
            variant="unstyled"
            fw={700}
            value={view.title}
            onChange={(e) => handleTitle(e.currentTarget.value)}
            aria-label="View title"
          />
          <Group gap="xs">
            <Tooltip label="Read now">
              <ActionIcon
                variant="default"
                onClick={readNow}
                aria-label="Read now"
              >
                <IconRefresh size={16} />
              </ActionIcon>
            </Tooltip>
            <Select
              size="xs"
              w={90}
              data={Object.keys(RATES)}
              value={view.rate}
              onChange={(v) => handleRate(v ?? "None")}
              aria-label="Refresh rate"
              allowDeselect={false}
            />
            <Button
              size="xs"
              variant="subtle"
              color="gray"
              onClick={() => removeView(view.id)}
            >
              Remove view
            </Button>
          </Group>
        </Group>
        {view.entries.length === 0 ? (
          <Text c="dimmed" size="sm">
            Empty. Search the Map and press Add to put Entries here.
          </Text>
        ) : (
          <Table striped highlightOnHover>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Name</Table.Th>
                <Table.Th>Value</Table.Th>
                <Table.Th>Raw</Table.Th>
                <Table.Th>Address</Table.Th>
                <Table.Th />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {view.entries.map((name) => {
                const v = values[name];
                return (
                  <Table.Tr key={name}>
                    <Table.Td>
                      <Tooltip
                        label={v?.Description || name}
                        multiline
                        w={360}
                        disabled={!v?.Description}
                      >
                        <Text size="sm">{name}</Text>
                      </Tooltip>
                    </Table.Td>
                    <Table.Td>
                      {v?.Error ? (
                        <Text size="sm" c="red">
                          {v.Error}
                        </Text>
                      ) : (
                        <Text size="sm" fw={600}>
                          {v?.Value ?? "…"}
                        </Text>
                      )}
                    </Table.Td>
                    <Table.Td>
                      <Text size="xs" ff="monospace" c="dimmed">
                        {formatWords(v?.Raw)}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      <Text size="xs" c="dimmed">
                        {v ? formatAddress(v.Kind, v.Address) : ""}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      <Group gap={4} justify="flex-end" wrap="nowrap">
                        {v?.Writable ? (
                          <Tooltip
                            label={
                              writesEnabled
                                ? "Write"
                                : "Read-only: enable writes first"
                            }
                          >
                            <ActionIcon
                              variant="subtle"
                              disabled={!writesEnabled}
                              onClick={() => setWriting(v)}
                              aria-label={`Write ${name}`}
                            >
                              <IconPencil size={16} />
                            </ActionIcon>
                          </Tooltip>
                        ) : null}
                        <ActionIcon
                          variant="subtle"
                          color="gray"
                          onClick={() => handleRemove(name)}
                          aria-label={`Remove ${name}`}
                        >
                          <IconX size={16} />
                        </ActionIcon>
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                );
              })}
            </Table.Tbody>
          </Table>
        )}
        {error ? (
          <Text size="sm" c="red">
            {error}
          </Text>
        ) : null}
      </Stack>
      {writing ? (
        <EntryWriteModal
          entry={writing.Name}
          kind={writing.Kind}
          address={writing.Address}
          unit={writing.Unit}
          onClose={handleWriteDone}
        />
      ) : null}
    </Paper>
  );
}
