<script lang="ts">
	import { onMount } from 'svelte';
	import { api, fmtClock, fmtElapsed, who, type Settings, type Run, type Session } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import Icon from '#lib/Icon.svelte';

	let settings = $state<Settings | null>(null);
	let view = $state<'latest' | 'fastest'>('latest');
	let manual = $state('');
	let manualStart = $state(false);
	let manualMsg = $state<{ ok: boolean; text: string } | null>(null);

	let sessions = $state<Session[]>([]);
	async function loadSessions() {
		sessions = (await api.get<{ sessions: Session[] }>('/api/sessions')).sessions;
	}
	onMount(async () => {
		settings = await api.get<Settings>('/api/settings');
		await loadSessions();
	});
	$effect(() => {
		live.schedule;
		loadSessions();
	});
	const running = $derived(sessions.find((x) => x.status === 'running'));
	const sessionName = (id: number) => sessions.find((x) => x.id === id)?.name ?? '';
	const splitNames = $derived(settings?.course?.slice(1, -1).map((p) => p.name) ?? []);

	// Each rider's best run, fastest first.
	const best = $derived.by(() => {
		const m = new Map<string, Run>();
		for (const r of live.runs) {
			if (running && r.session_id !== running.id) continue;
			const b = m.get(r.transponder);
			if (!b || r.elapsed_ms < b.elapsed_ms) m.set(r.transponder, r);
		}
		return [...m.values()].sort((a, b) => a.elapsed_ms - b.elapsed_ms);
	});
	const shown = $derived(view === 'latest' ? live.runs.slice(0, 100) : best);
	const last = $derived(live.runs[0]);
	const lastRank = $derived(last ? best.findIndex((r) => r.transponder === last.transponder) + 1 : 0);
	const lastIsPB = $derived(!!last && best[lastRank - 1]?.finish_id === last.finish_id);
	const leader = $derived(best[0]);
	function ordinal(n: number) {
		const s = ['th', 'st', 'nd', 'rd'];
		const v = n % 100;
		return n + (s[(v - 20) % 10] || s[v] || s[0]);
	}

	async function addManual(e: Event) {
		e.preventDefault();
		const v = manual.trim();
		if (!v) return;
		const isBib = /^\d{1,5}$/.test(v);
		try {
			await api.post('/api/passings', isBib ? { bib: v, start: manualStart } : { transponder: v, start: manualStart });
			manualMsg = { ok: true, text: `Recorded ${isBib ? 'bib ' + v : v} at ${manualStart ? settings?.start_point : settings?.timing_point}.` };
			manual = '';
		} catch (err) {
			manualMsg = { ok: false, text: (err as Error).message };
		}
	}
</script>

<div class="page">
	<div class="page-head">
		<div>
			<h1>{settings?.event_name || 'Live timing'}</h1>
			<p>{running ? `Now running: ${running.name}` : 'No session running. Start one on the Race day page to file runs under it.'}</p>
		</div>
		<div class="row">
			<a class="btn btn-default" href="/api/runs.csv"><Icon name="download" />Export runs</a>
		</div>
	</div>

	<section class="hero card">
		<div class="clock">
			<p class="muted small">Latest finish</p>
			{#if last}
				<p class="time">{fmtElapsed(last.elapsed_ms)}</p>
				<p class="who">
					<span class="strong">{who(last.participant) || last.transponder}</span>
					{#if last.participant?.bib}<span class="muted">Bib {last.participant.bib}</span>{/if}
					<span class="muted">Run {last.run_no}</span>
				</p>
				<div class="row">
					{#if lastIsPB && lastRank === 1}<span class="badge brand">Fastest today</span>
					{:else if lastIsPB}<span class="badge ok">Personal best, {ordinal(lastRank)} overall</span>
					{:else}<span class="badge">{ordinal(lastRank)} overall on best run</span>{/if}
					{#if leader && leader.finish_id !== last.finish_id}
						<span class="muted small">+{fmtElapsed(last.elapsed_ms - leader.elapsed_ms)} to the leader</span>
					{/if}
				</div>
			{:else}
				<p class="time faint">0:00.000</p>
				<p class="muted">Waiting for the first run. A run is a {settings?.start_point ?? 'start'} passing followed by a {settings?.finish_point ?? 'finish'} read of the same chip.</p>
			{/if}
		</div>
		<dl class="stats">
			<div><dt>Runs completed</dt><dd>{live.runs.length}</dd></div>
			<div><dt>Riders with a time</dt><dd>{best.length}</dd></div>
			<div><dt>Leader</dt><dd class="lead-time">{leader ? fmtElapsed(leader.elapsed_ms) : '–'}</dd><dd class="muted small">{leader ? who(leader.participant) || leader.transponder : ''}</dd></div>
		</dl>
	</section>

	<div class="split">
		<section class="card">
			<div class="card-head">
				<h2>Runs</h2>
				<div class="segmented" role="group" aria-label="Order">
					<button aria-pressed={view === 'latest'} onclick={() => (view = 'latest')}>Latest</button>
					<button aria-pressed={view === 'fastest'} onclick={() => (view = 'fastest')}>{running ? `${running.name} leaderboard` : 'Leaderboard'}</button>
				</div>
			</div>
			<div class="table-wrap runs">
				<table>
					<thead>
						<tr><th class="num">{view === 'fastest' ? 'Pos' : '#'}</th><th>Rider</th><th>Bib</th><th>Session</th><th class="num">Run</th><th>Finished</th>{#each splitNames as n}<th class="num">{n}</th>{/each}<th class="num">Time</th></tr>
					</thead>
					<tbody>
						{#each shown as r, i (r.finish_id)}
							<tr class={{ arrived: view === 'latest' && i === 0 }}>
								<td class="num muted">{view === 'fastest' ? i + 1 : live.runs.length - i}</td>
								<td>{#if r.participant}<span class="strong">{who(r.participant)}</span>{:else}<span class="mono muted">{r.transponder}</span>{/if}</td>
								<td>{r.participant?.bib ?? ''}</td>
								<td class="muted">{sessionName(r.session_id)}</td>
								<td class="num">{r.run_no}</td>
								<td class="mono muted">{fmtClock(r.finish)}</td>
								{#each splitNames as n}<td class="num mono muted">{r.splits?.find((x) => x.point === n) ? fmtElapsed(r.splits.find((x) => x.point === n)!.elapsed_ms) : ''}</td>{/each}
								<td class="num mono strong">{fmtElapsed(r.elapsed_ms)}</td>
							</tr>
						{:else}
							<tr><td colspan={7 + splitNames.length} class="empty"><b>No runs yet</b>Runs appear here as riders cross the finish.</td></tr>
						{/each}
					</tbody>
				</table>
			</div>
		</section>

		<section class="card manual">
			<div class="card-head"><h2>Add a missed read</h2></div>
			<form class="card-body stack" onsubmit={addManual}>
				<label class="field">
					<span>Bib number or chip code</span>
					<input class="input mono" bind:value={manual} placeholder="12" />
				</label>
				<label class="check"><input type="checkbox" bind:checked={manualStart} /> Record at {settings?.start_point ?? 'the start'} instead of {settings?.timing_point ?? 'the finish'}</label>
				<button class="btn btn-primary" type="submit">Record passing</button>
				{#if manualMsg}<p class="small" style:color={manualMsg.ok ? 'var(--ok)' : 'var(--bad)'}>{manualMsg.text}</p>{/if}
			</form>
		</section>
	</div>

	<section class="card" style="margin-top:16px">
		<div class="card-head">
			<div><h2>Latest reads</h2><p class="sub">The most recent chip reads from the box</p></div>
			<a class="btn btn-default btn-sm" href="/reads">View all chip reads</a>
		</div>
		<div class="table-wrap feed">
			<table>
				<thead>
					<tr><th>Time</th><th>Point</th><th>Chip</th><th>Rider</th><th>Box</th><th class="num">Loop</th><th class="num">Hits</th><th class="num">Signal</th><th class="num">Battery</th></tr>
				</thead>
				<tbody>
					{#each live.passings as p (p.id)}
						<tr class={{ arrived: p.id === live.fresh }}>
							<td class="mono">{fmtClock(p.timestamp)}</td>
							<td>
								<span class={['badge', p.timing_point === settings?.finish_point ? 'brand' : '']}>{p.timing_point}</span>
								{#if p.flag === 'repeat'}<span class="badge" title="Inside the repeat window, so not counted">Repeat</span>{:else if p.flag === 'assign'}<span class="badge" title="Used to assign this chip to a rider">Assignment</span>{/if}
								{#if p.detail.stored}<span class="faint small" title="Recorded by the loop and read out of the chip at the box"> stored</span>{/if}
							</td>
							<td class="mono">{p.transponder}</td>
							<td>{#if p.participant}{who(p.participant)} <span class="muted">#{p.participant.bib}</span>{:else}<span class="faint">Unassigned</span>{/if}</td>
							<td class="muted">{p.detail.box_id ?? ''}</td>
							<td class="num">{p.detail.loop_id || ''}</td>
							<td class="num">{p.detail.hits || ''}</td>
							<td class="num">{p.detail.rssi ? p.detail.rssi.toFixed(1) + ' dBm' : ''}</td>
							<td class="num">{p.detail.battery ? p.detail.battery.toFixed(2) + ' V' : ''}</td>
						</tr>
					{:else}
						<tr><td colspan="9" class="empty"><b>No passings yet</b>Connect the timing box, or choose the simulator in Settings to try things out.</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>
</div>

<style>
	.hero { display: grid; grid-template-columns: minmax(0, 1fr) auto; margin-bottom: 16px; overflow: hidden; }
	.clock { padding: 22px 24px; display: grid; gap: 8px; align-content: start; }
	.time { font: 500 clamp(52px, 7vw, 84px)/1 var(--mono); letter-spacing: -0.04em; color: var(--ink); font-variant-numeric: tabular-nums; }
	.who { display: flex; flex-wrap: wrap; gap: 6px 14px; font-size: 15px; }
	.stats { margin: 0; display: grid; grid-template-rows: repeat(3, auto); border-left: 1px solid var(--line); background: var(--sunken); min-width: 230px; }
	.stats div { padding: 14px 22px; border-bottom: 1px solid var(--line); }
	.stats div:last-child { border-bottom: 0; }
	.stats dt { font-size: 12.5px; color: var(--ink-3); }
	.stats dd { margin: 2px 0 0; font: 600 22px/1.2 var(--sans); color: var(--ink); }
	.stats dd.lead-time { font: 500 20px/1.2 var(--mono); }
	.stats dd.small { font: 400 12.5px/1.4 var(--sans); }
	.split { display: grid; grid-template-columns: minmax(0, 1fr) 300px; gap: 16px; align-items: start; }
	.runs { max-height: 520px; overflow-y: auto; }
	.feed { max-height: 440px; overflow-y: auto; }
	@media (max-width: 1080px) { .split { grid-template-columns: minmax(0, 1fr); } }
	@media (max-width: 720px) {
		.hero { grid-template-columns: minmax(0, 1fr); }
		.stats { border-left: 0; border-top: 1px solid var(--line); grid-template-rows: none; grid-template-columns: repeat(3, minmax(0, 1fr)); min-width: 0; }
		.stats div { border-bottom: 0; border-right: 1px solid var(--line); padding: 12px 14px; }
		.stats div:last-child { border-right: 0; }
		.clock { padding: 18px 16px; }
	}
</style>
