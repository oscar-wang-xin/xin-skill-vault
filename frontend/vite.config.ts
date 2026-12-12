import { defineConfig } from "vite";
import { fileURLToPath, URL } from "node:url";
import vue from "@vitejs/plugin-vue";
import tailwindcss from "@tailwindcss/vite";
import wails from "@wailsio/runtime/plugins/vite";

export default defineConfig({
  build: {
    rollupOptions: {
      output: {
        // 框架运行时单独成 chunk：业务代码改动不会改它的哈希，长期缓存才有效。
        // 不指定的话 Vue 会被并进某个按入口命名的共享 chunk（曾经叫 confirm）。
        // rolldown 只接受函数形式，传对象会报 "manualChunks is not a function"。
        manualChunks(id: string) {
          if (!id.includes("node_modules")) return;
          if (
            id.includes("node_modules/vue/") ||
            id.includes("node_modules/@vue/") ||
            id.includes("node_modules/pinia/") ||
            id.includes("node_modules/vue-router/")
          ) {
            return "vendor";
          }
        },
      },
    },
  },
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
    // 使用帮助的唯一源在仓库根的 docs/help.md，前端用 ?raw 引它；
    // 默认 fs.allow 只到 frontend/，这里放开到仓库根。
    fs: {
      allow: [fileURLToPath(new URL("..", import.meta.url))],
    },
  },
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  plugins: [vue(), tailwindcss(), wails("./bindings")],
});
