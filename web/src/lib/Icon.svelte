<script lang="ts">
	// Small stroke icon set (24px grid, 1.75 stroke), drawn for this app.
	let { name, size = 16 }: { name: string; size?: number } = $props();
	const paths: Record<string, string> = {
		live: 'M3 12h4l3-8 4 16 3-8h4',
		device: 'M4 7h16v10H4zM8 17v3M16 17v3M8 11h.01M12 11h4',
		riders: 'M16 19v-1a4 4 0 0 0-4-4H7a4 4 0 0 0-4 4v1M9.5 10a3 3 0 1 0 0-6 3 3 0 0 0 0 6M21 19v-1a4 4 0 0 0-3-3.9M16 4.1a3 3 0 0 1 0 5.8',
		relay: 'M4 12h11M11 6l6 6-6 6M20 5v14',
		settings: 'M4 7h10M18 7h2M4 17h4M12 17h8M14 4v6M8 14v6',
		sun: 'M12 4V2M12 22v-2M4 12H2M22 12h-2M5.6 5.6 4.2 4.2M19.8 19.8l-1.4-1.4M5.6 18.4l-1.4 1.4M19.8 4.2l-1.4 1.4M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8',
		moon: 'M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5',
		monitor: 'M3 5h18v11H3zM8 20h8M12 16v4',
		download: 'M12 4v11M7 10l5 5 5-5M5 20h14',
		upload: 'M12 20V9M7 14l5-5 5 5M5 4h14',
		plus: 'M12 5v14M5 12h14',
		search: 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14M20 20l-4-4',
		scan: 'M4 8V5a1 1 0 0 1 1-1h3M16 4h3a1 1 0 0 1 1 1v3M20 16v3a1 1 0 0 1-1 1h-3M8 20H5a1 1 0 0 1-1-1v-3M8 12h8',
		power: 'M12 3v9M6.3 6.3a8 8 0 1 0 11.4 0',
		send: 'M4 12 20 4l-6 16-3-7z',
		tag: 'M3 12V4h8l9 9-8 8zM7.5 7.5h.01',
		flag: 'M5 21V4M5 4h11l-2 4 2 4H5',
		route: 'M6 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4M18 9a2 2 0 1 0 0-4 2 2 0 0 0 0 4M6 15V9a4 4 0 0 1 4-4h6M18 9v6a4 4 0 0 1-4 4H8',
		up: 'm6 15 6-6 6 6',
		down: 'm6 9 6 6 6-6',
		trash: 'M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3',
		play: 'M7 5v14l11-7z',
		check: 'm5 12 5 5 9-10',
		history: 'M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5M12 7v5l3 2',
		chevron: 'm9 6 6 6-6 6'
	};
</script>

<svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
	<path d={paths[name]} />
</svg>
