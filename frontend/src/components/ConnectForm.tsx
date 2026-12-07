import { Button, NumberInput, Stack, TextInput } from "@mantine/core";
import { useConnectForm } from "./useConnectForm";

/** Connect to a device by address. Connecting remembers it as a Saved device. */
export default function ConnectForm() {
  const {
    connected,
    host,
    setHost,
    port,
    setPort,
    unit,
    setUnit,
    busy,
    handleConnect,
    handleDisconnect,
    handleUnitCommit,
  } = useConnectForm();

  return (
    <Stack gap="xs">
      <TextInput
        label="IP address"
        placeholder="192.168.1.100"
        value={host}
        onChange={(e) => setHost(e.currentTarget.value)}
        onKeyDown={(e) => (e.key === "Enter" ? handleConnect() : null)}
        disabled={connected}
      />
      <NumberInput
        label="Port"
        value={port}
        onChange={setPort}
        min={1}
        max={65535}
        disabled={connected}
      />
      <NumberInput
        label="Unit ID"
        value={unit}
        onChange={setUnit}
        onBlur={handleUnitCommit}
        min={0}
        max={255}
      />
      {connected ? (
        <Button variant="default" onClick={handleDisconnect}>
          Disconnect
        </Button>
      ) : (
        <Button onClick={handleConnect} loading={busy}>
          Connect
        </Button>
      )}
    </Stack>
  );
}
