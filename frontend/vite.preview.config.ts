// S14 UI preview harness (tooling, never shipped): the real frontend against a mocked Wails runtime.
// Used by scripts/ui-shots.ps1. Serve with:  npx vite --config vite.preview.config.ts
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

export default defineConfig({
  base: "./",
  resolve: {
    alias: { "@wailsio/runtime": fileURLToPath(new URL("./preview/runtime-mock.ts", import.meta.url)) },
  },
  server: { host: "127.0.0.1", port: 5174, strictPort: true },
});
