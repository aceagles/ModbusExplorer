import { useEffect } from "react";
import {
  AppShell,
  Burger,
  Divider,
  Group,
  ScrollArea,
  Stack,
  Title,
} from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { AppVersion } from "./components/AppVersion";
import ConnectForm from "./components/ConnectForm";
import { HeaderStatus } from "./components/HeaderStatus";
import { MapPicker } from "./components/MapPicker";
import { StartScreen } from "./components/StartScreen";
import { Workspace } from "./components/Workspace";
import { WriteUnlock } from "./components/WriteUnlock";
import { subscribeToBackend, useAppStore } from "./store/appStore";

export default function App() {
  const [collapsed, { toggle }] = useDisclosure();
  const connected = useAppStore((s) => s.connected);

  useEffect(() => subscribeToBackend(), []);

  return (
    <AppShell
      header={{ height: 48 }}
      navbar={{
        width: 280,
        breakpoint: "sm",
        collapsed: { mobile: collapsed, desktop: collapsed },
      }}
      padding="md"
    >
      <AppShell.Header px="md">
        <Group h="100%" justify="space-between" wrap="nowrap">
          <Group wrap="nowrap">
            <Burger onClick={toggle} size="sm" aria-label="Toggle side panel" />
            <Title order={3}>Modbus Explorer</Title>
            <AppVersion />
          </Group>
          <HeaderStatus />
        </Group>
      </AppShell.Header>

      <AppShell.Navbar p="md">
        <ScrollArea>
          <Stack>
            <ConnectForm />
            <Divider />
            <MapPicker />
            <Divider />
            <WriteUnlock />
          </Stack>
        </ScrollArea>
      </AppShell.Navbar>

      <AppShell.Main>
        {connected ? <Workspace /> : <StartScreen />}
      </AppShell.Main>
    </AppShell>
  );
}
