import { defineConfig } from "vite";

export default defineConfig({
  base: "./",
  build: {
    outDir: "dist",
    emptyOutDir: true,
    target: "es2022",
  },
  server: {
    // IPv4 loopback on purpose: in dev builds the Wails WebView loads http://wails.localhost:5173, and
    // WebView2 resolves *.localhost to 127.0.0.1. Vite's default "localhost" binds IPv6 ::1 only, which
    // left the window on a WebView2 error page.
    host: "127.0.0.1",
    port: 5173,
    strictPort: true,
  },
});
