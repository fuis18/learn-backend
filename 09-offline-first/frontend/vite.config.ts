import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import path from "path";
import { visualizer } from "rollup-plugin-visualizer";

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    visualizer({
      open: true,
      gzipSize: true,
      brotliSize: true,
    }),
  ],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    host: true,
    port: 5173,
    // Allow the dev server to be reached as both localhost and
    // admin.localhost so the SPA can be exercised against the subdomain
    // branch of the router without TLS. Add both to /etc/hosts or use
    // dnsmasq if your machine does not resolve *.localhost by default.
    allowedHosts: [".localhost"],
    hmr: {
      // Keep WebSocket HMR working across subdomains by binding to the
      // current host (admin.localhost:5173 hits the same dev server).
      host: "localhost",
    },
    proxy: {
      "/api": {
        target: process.env.API_PROXY_TARGET ?? "http://localhost:8080",
        changeOrigin: true,
      },
    },
  },
  // Same proxy as dev so `pnpm build && pnpm preview` can exercise the
  // Service Worker against the real backend (the manual offline test:
  // DevTools → Network → Offline while serving the built app).
  preview: {
    proxy: {
      "/api": {
        target: process.env.API_PROXY_TARGET ?? "http://localhost:8080",
        changeOrigin: true,
      },
    },
  },
  build: {
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: "vendor-react",
              test: /node_modules[\\/](?:\.pnpm[\\/][^\\/]+[\\/]node_modules[\\/])?(react|react-dom|react-router|scheduler)[\\/]/,
            },
            {
              name: "vendor-query",
              test: /node_modules[\\/](?:\.pnpm[\\/][^\\/]+[\\/]node_modules[\\/])?@tanstack[\\/]/,
            },
            {
              name: "vendor-ui",
              test: /node_modules[\\/](?:\.pnpm[\\/][^\\/]+[\\/]node_modules[\\/])?(@base-ui|@floating-ui)[\\/]/,
            },
            {
              name: "vendor-forms",
              test: /node_modules[\\/](?:\.pnpm[\\/][^\\/]+[\\/]node_modules[\\/])?(react-hook-form|@hookform|react-day-picker|date-fns|@date-fns)[\\/]/,
            },
            {
              name: "vendor-zod",
              test: /node_modules[\\/](?:\.pnpm[\\/][^\\/]+[\\/]node_modules[\\/])?zod[\\/]/,
            },
          ],
        },
      },
    },
  },
});
