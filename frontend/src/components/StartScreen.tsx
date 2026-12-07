import {
  ActionIcon,
  Badge,
  Button,
  Card,
  Group,
  Menu,
  SimpleGrid,
  Stack,
  Text,
  Title,
} from "@mantine/core";
import { IconDots } from "@tabler/icons-react";
import { useStartScreen } from "./useStartScreen";
import { RenameDeviceModal } from "./RenameDeviceModal";

function lastUsed(iso: string): string {
  if (!iso) return "Never used";
  return `Last used ${new Date(iso).toLocaleString()}`;
}

/** The Saved devices. One click loads a device's Map and connects, read-only. */
export function StartScreen() {
  const {
    devices,
    error,
    busy,
    renaming,
    setRenaming,
    handleConnect,
    handleRename,
    handleDelete,
  } = useStartScreen();

  return (
    <Stack>
      <Title order={3}>Saved devices</Title>
      {error ? <Text c="red">{error}</Text> : null}
      {devices.length === 0 && !error ? (
        <Text c="dimmed">
          No saved devices yet. Connect to a device from the side panel and it
          will appear here next time.
        </Text>
      ) : null}
      <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
        {devices.map((d) => (
          <Card key={d.Name} withBorder padding="md">
            <Group justify="space-between" wrap="nowrap" align="flex-start">
              <Stack gap={2}>
                <Text fw={700}>{d.Name}</Text>
                <Text size="sm" c="dimmed">
                  {d.Host}:{d.Port} · unit {d.Unit}
                </Text>
              </Stack>
              <Menu position="bottom-end">
                <Menu.Target>
                  <ActionIcon
                    variant="subtle"
                    color="gray"
                    aria-label={`Options for ${d.Name}`}
                  >
                    <IconDots size={16} />
                  </ActionIcon>
                </Menu.Target>
                <Menu.Dropdown>
                  <Menu.Item onClick={() => setRenaming(d)}>Rename</Menu.Item>
                  <Menu.Item color="red" onClick={() => handleDelete(d.Name)}>
                    Delete
                  </Menu.Item>
                </Menu.Dropdown>
              </Menu>
            </Group>
            <Group gap="xs" mt="xs">
              {d.Map ? (
                <Badge variant="light" color={d.MapMissing ? "yellow" : "blue"}>
                  {d.MapMissing ? `Map missing: ${d.Map}` : d.Map}
                </Badge>
              ) : (
                <Badge variant="light" color="gray">
                  No Map
                </Badge>
              )}
              {d.Group ? <Badge variant="outline">{d.Group}</Badge> : null}
            </Group>
            <Text size="xs" c="dimmed" mt="xs">
              {lastUsed(d.LastUsed)}
            </Text>
            <Button
              mt="sm"
              fullWidth
              loading={busy === d.Name}
              onClick={() => handleConnect(d.Name)}
            >
              Connect
            </Button>
          </Card>
        ))}
      </SimpleGrid>
      {renaming ? (
        <RenameDeviceModal
          name={renaming.Name}
          onRename={handleRename}
          onClose={() => setRenaming(null)}
        />
      ) : null}
    </Stack>
  );
}
