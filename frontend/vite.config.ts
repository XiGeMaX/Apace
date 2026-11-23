import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

export default defineConfig({
  plugins: [vue()],
  server: {
    host: "127.0.0.1",
    port: 9245,
    strictPort: false,
  },
  build: {
    target: "es2022",
    outDir: "dist",
  },
});
