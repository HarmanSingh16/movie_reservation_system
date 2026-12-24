import { defineConfig } from "vite";
import path from "path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],

  server: {
    port: 3000,
    allowedHosts: ["b42d-202-131-146-230.ngrok-free.app"]
  },
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
      "@mrs/openapi": path.resolve(
        __dirname,
        "../../packages/openapi/src"
      ),
      "@mrs/zod": path.resolve(__dirname, "../../packages/zod/src"),
    },
  },
});
