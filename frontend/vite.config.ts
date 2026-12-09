import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// SPA: every route falls back to index.html; the Go binary serves the build output.
			adapter: adapter({ fallback: 'index.html', strict: false })
		})
	],
	server: {
		port: 5174,
		strictPort: true,
		proxy: {
			'/api': { target: 'http://localhost:8090', changeOrigin: false }
		}
	}
});
