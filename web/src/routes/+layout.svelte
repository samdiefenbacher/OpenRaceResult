<script lang="ts">
	import '../app.css';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api } from '#lib/api.ts';
	import { live, startLive } from '#lib/live.svelte.ts';

	let { children } = $props();

	const links = [
		{ href: '/', label: 'Live' },
		{ href: '/device', label: 'Device' },
		{ href: '/riders', label: 'Riders' },
		{ href: '/relay', label: 'Relay' },
		{ href: '/settings', label: 'Settings' }
	];

	onMount(startLive);

	let busy = $state(false);
	const running = $derived(live.status !== null && live.status.state !== 'stopped');

	async function toggle() {
		busy = true;
		try {
			await api.post(running ? '/api/reader/stop' : '/api/reader/start');
		} catch (e) {
			alertMsg = (e as Error).message;
		} finally {
			busy = false;
		}
	}
	let alertMsg = $state('');
</script>

<div class="nav-wrap">
	<nav class="wrap nav">
		<a class="brand" href="/" aria-label="OpenRaceResult home">
			<img src="/icon-180.png" alt="" width="22" height="22" />
			<span class="wordmark">OpenRaceResult</span>
		</a>
		<div class="links">
			{#each links as l}
				<a href={l.href} aria-current={page.url.pathname === l.href ? 'page' : undefined}>{l.label}</a>
			{/each}
		</div>
		<div class="actions">
			<span class="link-state" title={live.status?.error || live.status?.detail}>
				<i class={['dot', { on: live.status?.state === 'connected', bad: live.status?.state === 'error' }]}></i>
				<span class="st hide-m">{live.status?.state ?? 'loading'}</span>
				{#if live.status?.source}<span class="src hide-m">{live.status.source}</span>{/if}
			</span>
			<button class="btn btn-sm {running ? 'btn-secondary' : 'btn-accent'}" onclick={toggle} disabled={busy}>
				{running ? 'Disconnect' : 'Connect'}
			</button>
		</div>
	</nav>
	<div class="wrap mobile-links">
		{#each links as l}
			<a href={l.href} aria-current={page.url.pathname === l.href ? 'page' : undefined}>{l.label}</a>
		{/each}
	</div>
</div>

{#if !live.connected}
	<div class="wrap"><div class="alert err" style="margin-top:12px">Lost connection to the OpenRaceResult app. Reconnecting…</div></div>
{/if}
{#if alertMsg}
	<div class="wrap"><div class="alert err" style="margin-top:12px">{alertMsg} <button class="btn btn-ghost btn-sm" onclick={() => (alertMsg = '')}>Dismiss</button></div></div>
{/if}

<main class="wrap">
	{@render children()}
</main>

<footer class="wrap">
	<div class="foot fine">
		<span>OpenRaceResult · open-source race timing</span>
		<span>{live.status?.lines ?? 0} lines · {live.status?.passings ?? 0} reads this session</span>
	</div>
</footer>

<style>
	.nav-wrap { position: sticky; top: 0; z-index: 50; background: var(--bg); border-bottom: 1px solid var(--line); }
	.nav { height: var(--nav-h); display: flex; align-items: center; gap: 28px; }
	.brand { display: inline-flex; align-items: center; gap: 9px; color: var(--tx); }
	.brand img { display: block; }
	.wordmark { font: 700 24px/1 var(--f-disp); transform: translateY(-1px); }
	.links { display: flex; gap: 22px; }
	.links a, .mobile-links a { font-size: 13px; color: var(--t3); transition: color var(--t); position: relative; }
	.links a:hover, .links a[aria-current='page'], .mobile-links a[aria-current='page'] { color: var(--tx); }
	.links a[aria-current='page']::after { content: ''; position: absolute; left: 0; right: 0; bottom: -15px; height: 2px; background: var(--accent); }
	.actions { margin-left: auto; display: flex; align-items: center; gap: 12px; }
	.link-state { display: inline-flex; align-items: center; gap: 7px; font: 400 11px/1 var(--f-mono); letter-spacing: 0.04em; color: var(--t3); text-transform: uppercase; }
	.link-state .st { color: var(--tx); }
	.link-state .src { color: var(--t4); text-transform: none; max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.mobile-links { display: none; gap: 18px; height: 38px; align-items: center; border-top: 1px solid var(--line); overflow-x: auto; }
	.foot { display: flex; justify-content: space-between; gap: 12px; flex-wrap: wrap; padding: 28px 0 36px; margin-top: 40px; border-top: 1px solid var(--line); }
	@media (max-width: 860px) {
		.links { display: none; }
		.mobile-links { display: flex; }
		.nav { gap: 12px; }
	}
</style>
