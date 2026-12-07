import { Button, Select, Stack, Text } from "@mantine/core";
import { IconFolderOpen } from "@tabler/icons-react";
import { useMapPicker } from "./useMapPicker";

/** Chooses the Map for this session from the Maps folder, or opens a new file. */
export function MapPicker() {
  const { map, files, handleOpen, handleSelect } = useMapPicker();

  return (
    <Stack gap="xs">
      <Select
        label="Map"
        placeholder={files.length ? "Choose a Map" : "No Maps yet"}
        data={files}
        value={map?.File ?? null}
        onChange={handleSelect}
        clearable
        searchable
      />
      {map ? (
        <Text size="xs" c="dimmed">
          {map.Device} · {map.Entries} entries
        </Text>
      ) : null}
      <Button
        variant="default"
        leftSection={<IconFolderOpen size={16} />}
        onClick={handleOpen}
      >
        Open Map file…
      </Button>
    </Stack>
  );
}
