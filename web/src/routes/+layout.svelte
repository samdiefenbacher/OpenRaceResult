<script lang="ts">
	import '../app.css';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api } from '#lib/api.ts';
	import { live, startLive } from '#lib/live.svelte.ts';
	import { theme, setTheme, applyTheme, type ThemeChoice } from '#lib/theme.svelte.ts';
	import Icon from '#lib/Icon.svelte';
	import Logo from '#lib/Logo.svelte';

	let { children } = $props();

	const nav = [
		{ href: '/', label: 'Live timing', icon: 'live' },
		{ href: '/race', label: 'Race day', icon: 'flag' },
		{ href: '/reads', label: 'Chip reads', icon: 'history' },
		{ href: '/riders', label: 'Riders', icon: 'riders' },
		{ href: '/course', label: 'Course', icon: 'route' },
		{ href: '/device', label: 'Timing box', icon: 'device' },
		{ href: '/relay', label: 'Result sharing', icon: 'relay' },
		{ href: '/settings', label: 'Settings', icon: 'settings' }
	];
	const themes: { value: ThemeChoice; icon: string; label: string }[] = [
		{ value: 'light', icon: 'sun', label: 'Light' },
		{ value: 'dark', icon: 'moon', label: 'Dark' },
		{ value: 'system', icon: 'monitor', label: 'Match system' }
	];

	onMount(() => {
		applyTheme();
		startLive();
	});

	let busy = $state(false);
	let error = $state('');
	const linkState = $derived(live.status?.state ?? 'stopped');
	const running = $derived(linkState !== 'stopped');
	const badge = $derived(
		({ connected: ['ok', 'Connected'], connecting: ['warn', 'Connecting'], error: ['bad', 'Connection problem'], stopped: ['', 'Not connected'] } as Record<string, string[]>)[linkState] ?? ['', linkState]
	);

	async function toggle() {
		busy = true;
		error = '';
		try {
			await api.post(running ? '/api/reader/stop' : '/api/reader/start');
		} catch (e) {
			error = (e as Error).message;
		} finally {
			busy = false;
		}
	}
</script>

<div class="shell">
	<aside class="side">
		<a class="brand" href="/">
			<Logo size={26} />
			<span>OpenRaceResult</span>
		</a>
		<nav aria-label="Main">
			{#each nav as item}
				<a href={item.href} aria-current={page.url.pathname === item.href ? 'page' : undefined}>
					<Icon name={item.icon} />
					<span>{item.label}</span>
				</a>
			{/each}
		</nav>
		<div class="side-foot">
			<div class="segmented theme" role="group" aria-label="Theme">
				{#each themes as t}
					<button aria-pressed={theme.choice === t.value} title={t.label} aria-label={t.label} onclick={() => setTheme(t.value)}>
						<Icon name={t.icon} size={14} />
					</button>
				{/each}
			</div>
			<p class="faint small">{live.status?.lines ?? 0} lines received</p>
		</div>
	</aside>

	<div class="main">
		<header class="top">
			<div class="top-status">
				<span class="badge {badge[0]}"><span class="pip"></span>{badge[1]}</span>
				{#if live.status?.source && running}<span class="muted small src">{live.status.source}</span>{/if}
				{#if live.status?.error && linkState === 'error'}<span class="small err" title={live.status.error}>{live.status.error}</span>{/if}
			</div>
			<button class="btn {running ? 'btn-default' : 'btn-primary'}" onclick={toggle} disabled={busy}>
				<Icon name="power" />
				{running ? 'Disconnect' : 'Connect'}
			</button>
		</header>

		{#if !live.connected}
			<div class="page-notice"><div class="notice warn">The page lost contact with the OpenRaceResult app. Reconnecting automatically.</div></div>
		{/if}
		{#if error}
			<div class="page-notice"><div class="notice bad"><span class="grow">{error}</span><button class="btn btn-quiet btn-sm" onclick={() => (error = '')}>Dismiss</button></div></div>
		{/if}

		{@render children()}
	</div>
</div>

<style>
	.shell { display: grid; grid-template-columns: var(--side-w) minmax(0, 1fr); min-height: 100vh; }
	.side { position: sticky; top: 0; height: 100vh; display: flex; flex-direction: column; gap: 20px; padding: 16px 12px; background: var(--surface); border-right: 1px solid var(--line); }
	.brand { display: flex; align-items: center; gap: 10px; padding: 4px 8px; font: 600 15px/1 var(--sans); color: var(--ink); letter-spacing: -0.01em; }
	nav { display: grid; gap: 2px; }
	nav a { display: flex; align-items: center; gap: 10px; height: 36px; padding: 0 10px; border-radius: var(--r); color: var(--ink-2); font-weight: 500; transition: background-color var(--t), color var(--t); }
	nav a:hover { background: var(--hover); color: var(--ink); }
	nav a[aria-current='page'] { background: var(--brand-soft); color: var(--brand-ink); }
	.side-foot { margin-top: auto; display: grid; gap: 10px; padding: 0 8px; }
	.theme { justify-self: start; }
	.theme button { padding: 0 9px; }

	.main { min-width: 0; }
	.top { position: sticky; top: 0; z-index: 10; display: flex; align-items: center; justify-content: space-between; gap: 16px; height: 56px; padding: 0 28px; background: var(--canvas); border-bottom: 1px solid var(--line); }
	.top-status { display: flex; align-items: center; gap: 12px; min-width: 0; }
	.src, .err { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 380px; }
	.err { color: var(--bad); }
	.page-notice { max-width: 1280px; margin: 16px auto 0; padding: 0 28px; }

	@media (max-width: 900px) {
		.shell { grid-template-columns: minmax(0, 1fr); }
		.side { position: static; height: auto; flex-direction: row; flex-wrap: wrap; align-items: center; gap: 8px 12px; padding: 10px 16px; border-right: 0; border-bottom: 1px solid var(--line); }
		nav { display: flex; order: 3; width: 100%; overflow-x: auto; gap: 4px; }
		nav a { height: 32px; padding: 0 10px; white-space: nowrap; }
		nav a :global(svg) { display: none; }
		.side-foot { margin: 0 0 0 auto; padding: 0; }
		.side-foot p { display: none; }
		.top { padding: 0 16px; }
		.src, .err { display: none; }
		.page-notice { padding: 0 16px; }
	}
</style>
