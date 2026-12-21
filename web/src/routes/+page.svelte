<script lang="ts">
	import { onMount } from 'svelte';
	import { api, fmtClock, fmtElapsed, who, type Settings, type Run } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';

	let settings = $state<Settings | null>(null);
	let view = $state<'latest' | 'fastest'>('latest');
	let manual = $state('');
	let manualStart = $state(false);
	let manualMsg = $state('');

	onMount(async () => {
		settings = await api.get<Settings>('/api/settings');
	});

	// Fastest = each rider's best run, sorted by time.
	const shown = $derived.by(() => {
		if (view === 'latest') return live.runs.slice(0, 50);
		const best = new Map<string, Run>();
		for (const r of live.runs) {
			const b = best.get(r.transponder);
			if (!b || r.elapsed_ms < b.elapsed_ms) best.set(r.transponder, r);
		}
		return [...best.values()].sort((a, b) => a.elapsed_ms - b.elapsed_ms);
	});
	const lastRun = $derived(live.runs[0]);
	const onCourse = $derived.by(() => {
		// Riders with a start newer than their latest finish.
		if (!settings) return 0;
		const last = new Map<string, string>();
		for (const p of [...live.passings].reverse()) last.set(p.transponder, p.timing_point);
		return [...last.values()].filter((pt) => pt === settings!.start_point).length;
	});

	async function addManual(e: Event) {
		e.preventDefault();
		const v = manual.trim();
		if (!v) return;
		try {
			const isBib = /^\d{1,5}$/.test(v);
			await api.post('/api/passings', isBib ? { bib: v, start: manualStart } : { transponder: v, start: manualStart });
			manualMsg = `Recorded ${isBib ? 'bib ' + v : v} at ${manualStart ? settings?.start_point : settings?.timing_point}`;
			manual = '';
		} catch (err) {
			manualMsg = (err as Error).message;
		}
	}
</script>

<div class="rail"><span class="idx">01</span><span>Live</span><span class="meta">{settings?.event_date ?? ''}</span></div>

<header class="page-head">
	<h1>{settings?.event_name ?? 'Race'} <em>live</em></h1>
	<div class="stats ruled">
		<div><span class="label">Runs</span><b class="tab">{live.runs.length}</b></div>
		<div><span class="label">On course</span><b class="tab">{onCourse}</b></div>
		<div><span class="label">Last run</span><b class="tab mono">{lastRun ? fmtElapsed(lastRun.elapsed_ms) : '—'}</b></div>
	</div>
</header>

<div class="layout">
	<section class="panel">
		<div class="ph">
			<span><b>Runs</b> · {settings?.start_point ?? 'Start'} → {settings?.finish_point ?? 'Finish'}</span>
			<span class="end">
				<div class="seg" role="group" aria-label="Sort runs">
					<button aria-pressed={view === 'latest'} onclick={() => (view = 'latest')}>Latest</button>
					<button aria-pressed={view === 'fastest'} onclick={() => (view = 'fastest')}>Fastest</button>
				</div>
				<a class="btn btn-ghost btn-sm" href="/api/runs.csv">CSV</a>
			</span>
		</div>
		<div class="tbl-wrap">
			<table>
				<thead><tr><th class="num">{view === 'fastest' ? 'Pos' : '#'}</th><th>Bib</th><th>Rider</th><th>Cat</th><th class="num">Run</th><th>Start</th><th>Finish</th><th class="num">Time</th></tr></thead>
				<tbody>
					{#each shown as r, i (r.finish_id)}
						<tr class={{ fresh: view === 'latest' && i === 0 }}>
							<td class="num muted">{view === 'fastest' ? i + 1 : live.runs.length - i}</td>
							<td class="mono">{r.participant?.bib ?? ''}</td>
							<td>{#if r.participant}<span class="strong">{who(r.participant)}</span>{:else}<span class="mono muted">{r.transponder}</span>{/if}</td>
							<td class="muted">{r.participant?.category ?? ''}</td>
							<td class="num">{r.run_no}</td>
							<td class="mono muted">{fmtClock(r.start)}</td>
							<td class="mono muted">{fmtClock(r.finish)}</td>
							<td class="num mono time">{fmtElapsed(r.elapsed_ms)}</td>
						</tr>
					{:else}
						<tr><td colspan="8" class="empty">No completed runs yet. A run is a {settings?.start_point ?? 'start'} loop passing followed by a {settings?.finish_point ?? 'finish'} read of the same chip.</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>

	<aside class="grid side">
		<section class="panel">
			<div class="ph"><span>Device</span><a class="btn btn-ghost btn-sm" href="/device">Open</a></div>
			<div class="pb kv">
				<span class="label">Link</span><span class="mono">{live.status?.state ?? '—'}</span>
				<span class="label">Source</span><span class="mono ell">{live.status?.source || '—'}</span>
				<span class="label">Loop</span>
				<span class="mono">
					{#if live.status?.device?.active_connected}
						ch {live.status.device.loop_channel || '?'} · id {live.status.device.loop_id || '?'} · pwr {live.status.device.loop_power || '?'}
					{:else}—{/if}
				</span>
				<span class="label">Errors</span>
				<span class="mono">{live.status?.device?.errors?.length ? live.status.device.errors.join(', ') : 'none'}</span>
			</div>
		</section>

		<section class="panel">
			<div class="ph"><span>Manual entry</span></div>
			<form class="pb grid" onsubmit={addManual}>
				<label class="field"><span class="label">Bib or transponder</span><input class="inp mono" bind:value={manual} placeholder="12 or KCBKM93" /></label>
				<label class="check"><input type="checkbox" bind:checked={manualStart} /> Record as {settings?.start_point ?? 'start'}</label>
				<button class="btn btn-primary" type="submit">Record passing</button>
				{#if manualMsg}<p class="fine">{manualMsg}</p>{/if}
			</form>
		</section>
	</aside>
</div>

<section class="panel" style="margin-top:16px">
	<div class="ph">
		<span><b>Passings</b> · every read, newest first</span>
		<span class="end"><a class="btn btn-ghost btn-sm" href="/api/passings.csv">CSV</a></span>
	</div>
	<div class="tbl-wrap feed">
		<table>
			<thead><tr><th>Time</th><th>Point</th><th>Transponder</th><th>Bib</th><th>Rider</th><th>Device</th><th class="num">Loop</th><th class="num">Hits</th><th class="num">RSSI</th><th class="num">Batt</th></tr></thead>
			<tbody>
				{#each live.passings as p (p.id)}
					<tr class={{ fresh: p.id === live.fresh }}>
						<td class="mono">{fmtClock(p.timestamp)}</td>
						<td><span class={['tag', { hot: p.timing_point === settings?.finish_point }]}>{p.timing_point}</span>{#if p.detail.stored}<span class="tag" title="Stored in the tag at the loop and read out later">stored</span>{/if}</td>
						<td class="mono">{p.transponder}</td>
						<td class="mono">{p.participant?.bib ?? ''}</td>
						<td>{who(p.participant)}</td>
						<td class="mono muted">{p.detail.box_id ?? ''}</td>
						<td class="num mono">{p.detail.loop_id || ''}</td>
						<td class="num mono">{p.detail.hits || ''}</td>
						<td class="num mono">{p.detail.rssi ? p.detail.rssi.toFixed(1) : ''}</td>
						<td class="num mono">{p.detail.battery ? p.detail.battery.toFixed(2) + 'V' : ''}</td>
					</tr>
				{:else}
					<tr><td colspan="10" class="empty">Waiting for passings. Connect a device (or pick the simulator in Settings).</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
</section>

<style>
	.stats { grid-template-columns: repeat(3, minmax(110px, 1fr)); }
	.stats > div { padding: 10px 14px; display: grid; gap: 6px; }
	.stats b { font: 600 22px/1 var(--f-sans); color: var(--tx); }
	.stats b.mono { font: 400 20px/1 var(--f-mono); color: var(--accent); }
	.layout { display: grid; grid-template-columns: minmax(0, 1fr) 320px; gap: 16px; align-items: start; }
	.side { gap: 16px; }
	.kv { display: grid; grid-template-columns: 70px minmax(0, 1fr); gap: 10px 12px; align-items: center; font-size: 12.5px; color: var(--t2); }
	.ell { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	td.time { color: var(--tx); font-size: 14px; }
	.feed { max-height: 460px; overflow-y: auto; }
	.tag + .tag { margin-left: 4px; }
	@media (max-width: 1000px) { .layout { grid-template-columns: minmax(0, 1fr); } }
	@media (max-width: 640px) { .stats { grid-template-columns: repeat(3, 1fr); } .stats b { font-size: 18px; } }
</style>
