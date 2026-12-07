import { defineConfig } from "vitest/config";

// Kept apart from vite.config.ts: vitest brings its own newer Vite, and the
// tests are plain functions that need no React plugin or DOM.
export default defineConfig({
  test: { include: ["src/**/*.test.ts"], environment: "node" },
});
