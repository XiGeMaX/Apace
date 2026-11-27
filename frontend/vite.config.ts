import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

export default defineConfig({
  plugins: [vue()],
  server: {
    host: "127.0.0.1",
    port: 9245,
    strictPort: false,
    proxy: {
      "/ui-api": {
        target: "http://127.0.0.1:8080",
        changeOrigin: true,
        headers: {
          Origin: "http://127.0.0.1:8080",
        },
      },
    },
  },
  build: {
    target: "es2022",
    outDir: "dist",
  },
});
