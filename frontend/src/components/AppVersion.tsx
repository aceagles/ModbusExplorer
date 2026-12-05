import { useEffect, useState } from "react";
import { Text } from "@mantine/core";
import { Version } from "../../wailsjs/go/main/App";

/** The build version, so the copy on a machine can be identified. */
export function AppVersion() {
  const [version, setVersion] = useState("");
  useEffect(() => {
    Version()
      .then(setVersion)
      .catch(() => setVersion(""));
  }, []);
  return version ? (
    <Text size="xs" c="dimmed">
      {version}
    </Text>
  ) : null;
}
