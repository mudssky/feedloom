import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
	plugins: [react(), tailwindcss()],
	server: {
		port: 5173,
		proxy: {
			"/api": "http://127.0.0.1:8080",
			"/_jobloom": "http://127.0.0.1:8080",
			"/healthz": "http://127.0.0.1:8080",
		},
	},
	build: {
		outDir: "dist",
		emptyOutDir: true,
	},
	test: {
		environment: "jsdom",
		globals: true,
	},
});
