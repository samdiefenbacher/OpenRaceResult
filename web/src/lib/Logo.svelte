<script lang="ts">
	// The OpenRaceResult mark: a chip crossing the timing line.
	let { size = 24 }: { size?: number } = $props();
</script>

<svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
	<rect width="32" height="32" rx="7.5" fill="#3046E8" />
	<rect x="18" y="6" width="3.6" height="20" rx="1" fill="#fff" />
	<circle cx="14" cy="16" r="6.2" fill="#fff" stroke="#3046E8" stroke-width="2.2" />
</svg>
