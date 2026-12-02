import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  server: {
    port: 5173,
    // Stage 2 swaps this target for the Go service; the paths stay the same.
    proxy: { "/api": { target: "http://127.0.0.1:8787", changeOrigin: true } },
  },
});
