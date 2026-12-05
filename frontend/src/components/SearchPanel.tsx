import {
  Badge,
  Button,
  Group,
  Paper,
  ScrollArea,
  Select,
  Stack,
  Table,
  Text,
  TextInput,
} from "@mantine/core";
import { IconSearch } from "@tabler/icons-react";
import { formatAddress } from "../format";
import { NEW_VIEW, useSearchPanel } from "./useSearchPanel";

/** Search the loaded Map and add Entries to a View in one click. */
export function SearchPanel() {
  const {
    map,
    views,
    query,
    setQuery,
    results,
    error,
    target,
    setTarget,
    handleAdd,
  } = useSearchPanel();

  if (!map) {
    return (
      <Paper withBorder p="sm">
        <Text c="dimmed" size="sm">
          No Map loaded. Choose one in the side panel to read registers by name.
          Address groups below still work without a Map.
        </Text>
      </Paper>
    );
  }

  const viewOptions = [
    ...views.map((v) => ({ value: String(v.id), label: v.title })),
    { value: NEW_VIEW, label: "New view" },
  ];

  return (
    <Paper withBorder p="sm">
      <Stack gap="xs">
        <Group align="flex-end">
          <TextInput
            flex={1}
            label={`Search ${map.Device}`}
            placeholder="Name, description, bit name, or address (33, 0x0021)"
            leftSection={<IconSearch size={16} />}
            value={query}
            onChange={(e) => setQuery(e.currentTarget.value)}
          />
          <Select
            label="Add to"
            w={180}
            data={viewOptions}
            value={target}
            onChange={(v) => setTarget(v ?? NEW_VIEW)}
            allowDeselect={false}
          />
        </Group>
        {error ? (
          <Text c="red" size="sm">
            {error}
          </Text>
        ) : null}
        <ScrollArea.Autosize mah={320}>
          <Table striped highlightOnHover stickyHeader>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Name</Table.Th>
                <Table.Th>Address</Table.Th>
                <Table.Th>Type</Table.Th>
                <Table.Th>Description</Table.Th>
                <Table.Th />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {results.map((e) => (
                <Table.Tr key={e.Name}>
                  <Table.Td>
                    <Text size="sm" fw={500}>
                      {e.Name}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <Text size="xs">{formatAddress(e.Kind, e.Address)}</Text>
                    {e.DocAddress ? (
                      <Text size="xs" c="dimmed">
                        doc {e.DocAddress}
                      </Text>
                    ) : null}
                  </Table.Td>
                  <Table.Td>
                    <Group gap={4}>
                      <Text size="xs">
                        {e.Type || e.Kind}
                        {e.Unit ? ` · ${e.Unit}` : ""}
                      </Text>
                      {e.Writable ? (
                        <Badge size="xs" color="orange" variant="light">
                          writable
                        </Badge>
                      ) : null}
                    </Group>
                  </Table.Td>
                  <Table.Td>
                    <Text size="xs" lineClamp={2}>
                      {e.Description}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <Button size="compact-xs" onClick={() => handleAdd(e.Name)}>
                      Add
                    </Button>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </ScrollArea.Autosize>
        {results.length === 0 && !error ? (
          <Text c="dimmed" size="sm">
            No Entries match.
          </Text>
        ) : null}
      </Stack>
    </Paper>
  );
}
