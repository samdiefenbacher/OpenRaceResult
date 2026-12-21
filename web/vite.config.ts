import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

// The UI is a single-page app embedded in the Go binary (internal/server/dist).
// `npm run dev` proxies the API to a running `go run .` on :8360.
export default defineConfig({
	plugins: [
		sveltekit({
			compilerOptions: {
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			adapter: adapter({
				pages: '../internal/server/dist',
				assets: '../internal/server/dist',
				fallback: 'index.html'
			})
		})
	],
	server: {
		proxy: {
			'/api': 'http://127.0.0.1:8360',
			'/ws': { target: 'ws://127.0.0.1:8360', ws: true }
		}
	}
});
