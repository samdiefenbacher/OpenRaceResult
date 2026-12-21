<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { page } from '$app/state';
	import {
		api, dayLabel, fmtClock, fmtElapsed, kindLabel, who,
		type RaceDay, type Run, type Session, type SessionKind, type SessionResults, type Settings
	} from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import Icon from '#lib/Icon.svelte';

	let settings = $state<Settings | null>(null);
	let sessions = $state<Session[]>([]);
	let days = $state<RaceDay[]>([]);
	let day = $state(1);
	let selected = $state<number | null>(null);
	let results = $state<SessionResults | null>(null);
	let allRuns = $state<Run[]>([]);
	let editing = $state<Session | null>(null);
	let seedFrom = $state<number>(0);
	let err = $state('');
	let note = $state('');

	const blank = (): Session => ({ id: 0, name: '', kind: 'practice', day, position: 0, status: 'upcoming', max_runs: 0, advance: 0, heat_size: 4, category: '', runs: 0 });

	async function loadSchedule() {
		const r = await api.get<{ sessions: Session[]; days: RaceDay[]; today: number }>('/api/sessions');
		sessions = r.sessions;
		days = r.days;
		const linked = Number(page.url.searchParams.get('session')) || 0;
		if (linked && !untrack(() => selected) && r.sessions.some((x) => x.id === linked)) {
			selected = linked;
			day = r.sessions.find((x) => x.id === linked)!.day;
		}
		if (!untrack(() => selected)) {
			const running = r.sessions.find((x) => x.status === 'running');
			day = running?.day ?? (r.today || day);
			selected = running?.id ?? r.sessions.find((x) => x.day === day)?.id ?? null;
		}
	}

	async function loadResults() {
		const id = selected;
		if (!id) {
			results = null;
			return;
		}
		const [res, runs] = await Promise.all([api.get<SessionResults>(`/api/sessions/${id}/results`), api.get<Run[]>('/api/runs')]);
		if (id !== selected) return;
		results = res;
		allRuns = runs;
		if (res.session.kind === 'heats' || res.session.kind === 'final') {
			const earlier = sessions.filter((x) => x.id !== id && (x.day < res.session.day || (x.day === res.session.day && x.position < res.session.position)));
			if (!earlier.some((x) => x.id === seedFrom)) seedFrom = earlier[earlier.length - 1]?.id ?? 0;
		}
	}

	onMount(async () => {
		settings = await api.get<Settings>('/api/settings');
		await loadSchedule();
	});

	// Refresh when runs are filed or the schedule changes anywhere.
	$effect(() => {
		live.schedule;
		untrack(() => loadSchedule().then(loadResults));
	});
	$effect(() => {
		selected;
		untrack(loadResults);
	});

	const daySessions = $derived(sessions.filter((x) => x.day === day));
	const running = $derived(sessions.find((x) => x.status === 'running'));
	const sel = $derived(sessions.find((x) => x.id === selected));
	const splitNames = $derived(settings?.course?.slice(1, -1).map((p) => p.name) ?? []);
	const sessionRuns = $derived(allRuns.filter((r) => r.session_id === selected));

	function describe(x: Session) {
		const parts: string[] = [];
		if (x.kind === 'practice' || x.kind === 'qualifying') {
			parts.push(x.max_runs ? `Best of ${x.max_runs} run${x.max_runs > 1 ? 's' : ''}` : 'Unlimited runs');
			if (x.advance) parts.push(`top ${x.advance} advance`);
		} else {
			parts.push(`Heats of ${x.heat_size}`);
			if (x.kind === 'heats' && x.advance) parts.push(`top ${x.advance} per heat advance`);
		}
		if (x.category) parts.push(x.category + ' only');
		return parts.join(', ');
	}

	async function act(fn: () => Promise<unknown>, msg = '') {
		err = '';
		note = '';
		try {
			await fn();
			note = msg;
			await loadSchedule();
			await loadResults();
		} catch (x) {
			err = (x as Error).message;
		}
	}

	async function saveSession(e: Event) {
		e.preventDefault();
		if (!editing) return;
		const x = editing;
		await act(async () => {
			const saved = x.id ? await api.put<Session>(`/api/sessions/${x.id}`, x) : await api.post<Session>('/api/sessions', x);
			selected = saved.id;
			editing = null;
		});
	}

	function deleteEditing() {
		const id = editing?.id;
		if (!id) return;
		act(async () => {
			await api.del(`/api/sessions/${id}`);
			editing = null;
			selected = null;
		});
	}

	const setStatus = (x: Session, status: Session['status']) =>
		act(() => api.post(`/api/sessions/${x.id}/status`, { status }), status === 'running' ? `${x.name} is running. Finished runs are filed under it.` : '');
</script>

<div class="page">
	<div class="page-head">
		<div>
			<h1>Race day</h1>
			<p>Plan each day's sessions. Start a session when riders go out and every finished run is filed under it.</p>
		</div>
		{#if days.length > 1}
			<div class="segmented" role="group" aria-label="Race day">
				{#each days as d}
					<button aria-pressed={day === d.day} onclick={() => { day = d.day; selected = sessions.find((x) => x.day === d.day)?.id ?? null; }}>{dayLabel(d, days.length)}</button>
				{/each}
			</div>
		{/if}
	</div>

	{#if running}
		<div class="notice running">
			<span class="pulse"></span>
			<span class="grow"><b>{running.name}</b> is running{days.length > 1 ? ` (day ${running.day})` : ''}. Finished runs are filed under it.</span>
			<button class="btn btn-default btn-sm" onclick={() => setStatus(running, 'done')}><Icon name="check" />Finish session</button>
		</div>
	{/if}
	{#if err}<div class="notice bad gap">{err}</div>{/if}
	{#if note}<div class="notice gap"><span class="grow">{note}</span><button class="btn btn-quiet btn-sm" onclick={() => (note = '')}>Dismiss</button></div>{/if}

	<div class="split">
		<aside class="stack">
			<section class="card">
				<div class="card-head">
					<h2>{days.length > 1 ? `Day ${day} schedule` : 'Schedule'}</h2>
					<button class="btn btn-default btn-sm" onclick={() => (editing = blank())}><Icon name="plus" />Add session</button>
				</div>
				{#if daySessions.length}
					<ol class="schedule">
						{#each daySessions as x, i (x.id)}
							<li class={{ on: x.id === selected }}>
								<button class="pick" onclick={() => (selected = x.id)}>
									<span class="row">
										<span class="strong">{x.name}</span>
										{#if x.status === 'running'}<span class="badge ok"><span class="pip"></span>Running</span>
										{:else if x.status === 'done'}<span class="badge">Done</span>{/if}
									</span>
									<span class="small muted">{kindLabel[x.kind]}. {describe(x)}.</span>
									<span class="small faint">{x.runs} run{x.runs === 1 ? '' : 's'} filed</span>
								</button>
								<span class="tools">
									{#if x.status !== 'running'}
										<button class="btn btn-default btn-sm" onclick={() => setStatus(x, 'running')}><Icon name="play" />{x.status === 'done' ? 'Run again' : 'Start'}</button>
									{/if}
									<button class="btn btn-quiet btn-sm" aria-label="Move up" disabled={i === 0} onclick={() => act(() => api.post(`/api/sessions/${x.id}/move`, { dir: -1 }))}><Icon name="up" /></button>
									<button class="btn btn-quiet btn-sm" aria-label="Move down" disabled={i === daySessions.length - 1} onclick={() => act(() => api.post(`/api/sessions/${x.id}/move`, { dir: 1 }))}><Icon name="down" /></button>
									<button class="btn btn-quiet btn-sm" onclick={() => (editing = { ...x })}>Edit</button>
								</span>
							</li>
						{/each}
					</ol>
				{:else}
					<div class="card-body stack">
						<p class="muted">Nothing planned for this day yet. Start from a typical format and adjust it, or add sessions one at a time.</p>
						<button class="btn btn-default" onclick={() => act(() => api.post('/api/sessions/template', { template: 'downhill', day }))}>Practice, qualifying, heats and final</button>
						<button class="btn btn-default" onclick={() => act(() => api.post('/api/sessions/template', { template: 'time-trial', day }))}>Practice and timed runs</button>
					</div>
				{/if}
			</section>

			{#if editing}
				<section class="card">
					<div class="card-head"><h2>{editing.id ? 'Edit session' : 'New session'}</h2><button class="btn btn-quiet btn-sm" onclick={() => (editing = null)}>Cancel</button></div>
					<form class="card-body stack" onsubmit={saveSession}>
						<label class="field"><span>Name</span><input class="input" bind:value={editing.name} placeholder="Qualifying" /></label>
						<div class="cols-2">
							<label class="field"><span>Type</span>
								<select class="input" bind:value={editing.kind}>
									{#each Object.entries(kindLabel) as [k, label]}<option value={k as SessionKind}>{label}</option>{/each}
								</select>
							</label>
							{#if days.length > 1}
								<label class="field"><span>Day</span>
									<select class="input" bind:value={editing.day}>
										{#each days as d}<option value={d.day}>{dayLabel(d, days.length)}</option>{/each}
									</select>
								</label>
							{/if}
						</div>
						{#if editing.kind === 'practice' || editing.kind === 'qualifying'}
							<div class="cols-2">
								<label class="field"><span>Runs that count</span><input class="input" type="number" min="0" bind:value={editing.max_runs} /><span class="hint">0 counts every run. Best counted run ranks.</span></label>
								<label class="field"><span>Riders who advance</span><input class="input" type="number" min="0" bind:value={editing.advance} /><span class="hint">0 means nobody is cut.</span></label>
							</div>
						{:else}
							<div class="cols-2">
								<label class="field"><span>Riders per heat</span><input class="input" type="number" min="2" bind:value={editing.heat_size} /></label>
								{#if editing.kind === 'heats'}
									<label class="field"><span>Advance from each heat</span><input class="input" type="number" min="0" bind:value={editing.advance} /></label>
								{/if}
							</div>
							<p class="hint">Heats are ranked by finish order. Seed them from an earlier session once it's done.</p>
						{/if}
						<label class="field"><span>Category</span><input class="input" bind:value={editing.category} placeholder="Everyone" /><span class="hint">Limit results to one category, for example Junior.</span></label>
						<div class="row">
							<button class="btn btn-primary" type="submit">{editing.id ? 'Save session' : 'Add session'}</button>
							{#if editing.id}
								<span class="grow"></span>
								<button type="button" class="btn btn-danger" onclick={() => deleteEditing()}>Delete</button>
							{/if}
						</div>
					</form>
				</section>
			{/if}
		</aside>

		<section class="card results">
			{#if !sel || !results}
				<p class="empty"><b>No session selected</b>Pick a session from the schedule to see its results.</p>
			{:else}
				<div class="card-head">
					<div>
						<h2>{sel.name}</h2>
						<p class="sub">{kindLabel[sel.kind]}. {describe(sel)}.</p>
					</div>
					{#if sel.kind === 'heats' || sel.kind === 'final'}
						<div class="row">
							<select class="input seed-from" bind:value={seedFrom} aria-label="Seed from">
								<option value={0} disabled>Seed from…</option>
								{#each sessions.filter((x) => x.id !== sel.id) as x}<option value={x.id}>{days.length > 1 ? `Day ${x.day}: ` : ''}{x.name}</option>{/each}
							</select>
							<button class="btn btn-default" disabled={!seedFrom} onclick={() => act(() => api.post(`/api/sessions/${sel.id}/seed`, { from: seedFrom }), 'Heats seeded.')}>Seed heats</button>
						</div>
					{/if}
				</div>

				{#if results.standings}
					<div class="table-wrap">
						<table>
							<thead>
								<tr>
									<th class="num">Rank</th><th>Rider</th><th>Bib</th>
									{#each splitNames as n}<th class="num">{n}</th>{/each}
									<th class="num">Best</th><th class="num">Gap</th><th>Runs</th>
								</tr>
							</thead>
							<tbody>
								{#each results.standings as st (st.transponder)}
									<tr>
										<td class="num strong">{st.rank}</td>
										<td>{#if st.participant}<span class="strong">{who(st.participant)}</span>{:else}<span class="mono muted">{st.transponder}</span>{/if}{#if st.advances} <span class="badge ok">Advances</span>{/if}</td>
										<td>{st.participant?.bib ?? ''}</td>
										{#each splitNames as n}<td class="num mono muted">{st.best.splits?.find((x) => x.point === n) ? fmtElapsed(st.best.splits.find((x) => x.point === n)!.elapsed_ms) : ''}</td>{/each}
										<td class="num mono strong">{fmtElapsed(st.best.elapsed_ms)}</td>
										<td class="num mono muted">{st.gap_ms ? '+' + fmtElapsed(st.gap_ms) : ''}</td>
										<td class="runs mono">
											{#each st.runs as r}<span class={{ best: r.finish_id === st.best.finish_id }}>{fmtElapsed(r.elapsed_ms)}</span>{/each}
											{#if st.extra}<span class="faint" title="Runs beyond the limit don't count">+{st.extra} not counted</span>{/if}
										</td>
									</tr>
								{:else}
									<tr><td colspan={6 + splitNames.length} class="empty"><b>No runs yet</b>{sel.status === 'running' ? 'Runs appear here as riders finish.' : 'Start this session to file finished runs under it.'}</td></tr>
								{/each}
							</tbody>
						</table>
					</div>
				{:else if results.heats}
					{#if results.heats.length}
						<div class="heats">
							{#each results.heats as h (h.no)}
								<div class="heat">
									<h3>{sel.kind === 'final' ? 'Final' : `Heat ${h.no}`}</h3>
									<table>
										<thead><tr><th class="num">Place</th><th>Rider</th><th class="num">Seed</th><th class="num">Time</th><th></th><th></th></tr></thead>
										<tbody>
											{#each h.riders as l (l.participant.id)}
												<tr>
													<td class="num strong">{l.place || '–'}</td>
													<td><span class="strong">{who(l.participant)}</span> <span class="muted">#{l.participant.bib}</span></td>
													<td class="num muted">{l.seed}</td>
													<td class="num mono">{l.run ? fmtElapsed(l.run.elapsed_ms) : ''}</td>
													<td>{#if l.advances}<span class="badge ok">Advances</span>{/if}</td>
													<td class="actions">
														<select class="input mini" aria-label="Move to heat" value={h.no} onchange={(e) => act(() => api.put(`/api/sessions/${sel.id}/heats`, { participant_id: l.participant.id, heat: +(e.target as HTMLSelectElement).value }))}>
															{#each results.heats as hh}<option value={hh.no}>Heat {hh.no}</option>{/each}
															<option value={results.heats.length + 1}>New heat</option>
															<option value={0}>Remove</option>
														</select>
													</td>
												</tr>
											{/each}
										</tbody>
									</table>
								</div>
							{/each}
						</div>
					{:else}
						<p class="empty"><b>No heats yet</b>Choose the session to seed from, then Seed heats. Riders are spread across heats so each heat gets a fair mix of fast qualifiers.</p>
					{/if}
					{#if results.unseeded?.length}
						<p class="small muted pad">{results.unseeded.length} run{results.unseeded.length === 1 ? ' is' : 's are'} filed here by riders who aren't in a heat.</p>
					{/if}
				{/if}

				{#if sessionRuns.length}
					<details class="card-foot filed">
						<summary class="small">Runs filed under this session ({sessionRuns.length})</summary>
						<table>
							<thead><tr><th>Finished</th><th>Rider</th><th class="num">Time</th><th>Filed under</th></tr></thead>
							<tbody>
								{#each sessionRuns as r (r.finish_id)}
									<tr>
										<td class="mono muted">{fmtClock(r.finish)}</td>
										<td>{who(r.participant) || r.transponder}</td>
										<td class="num mono">{fmtElapsed(r.elapsed_ms)}</td>
										<td>
											<select class="input mini" value={r.session_id} onchange={(e) => act(() => api.put(`/api/runs/${r.finish_id}/session`, { session_id: +(e.target as HTMLSelectElement).value }))}>
												{#each sessions as x}<option value={x.id}>{days.length > 1 ? `Day ${x.day}: ` : ''}{x.name}</option>{/each}
												<option value={0}>Not in a session</option>
											</select>
										</td>
									</tr>
								{/each}
							</tbody>
						</table>
					</details>
				{/if}
			{/if}
		</section>
	</div>
</div>

<style>
	.split { display: grid; grid-template-columns: 330px minmax(0, 1fr); gap: 16px; align-items: start; }
	.gap { margin-bottom: 16px; }
	.running { margin-bottom: 16px; background: var(--ok-soft); color: var(--ok); }
	.pulse { width: 10px; height: 10px; border-radius: 50%; background: currentColor; animation: pulse 1.4s ease-in-out infinite; flex: none; }
	@keyframes pulse { 50% { opacity: 0.25; } }
	.schedule { list-style: none; margin: 0; padding: 0; }
	.schedule li { display: grid; gap: 8px; padding: 12px 16px; border-bottom: 1px solid var(--line); border-left: 3px solid transparent; }
	.schedule li:last-child { border-bottom: 0; }
	.schedule li.on { background: var(--brand-soft); border-left-color: var(--brand); }
	.pick { display: grid; gap: 3px; text-align: left; border: 0; padding: 0; background: transparent; }
	.tools { display: flex; flex-wrap: wrap; gap: 4px; }
	.seed-from { width: auto; min-width: 180px; }
	.runs span { margin-right: 10px; color: var(--ink-3); }
	.runs span.best { color: var(--ink); font-weight: 600; }
	.heats { display: grid; grid-template-columns: repeat(auto-fill, minmax(420px, 1fr)); gap: 1px; background: var(--line); }
	.heat { background: var(--surface); }
	.heat h3 { padding: 12px 16px 8px; }
	.mini { height: 28px; width: auto; font-size: 12.5px; padding: 0 6px; }
	.filed summary { cursor: pointer; color: var(--ink-2); }
	.filed table { margin-top: 10px; background: var(--surface); }
	.pad { padding: 10px 16px; }
	@media (max-width: 1180px) { .split { grid-template-columns: minmax(0, 1fr); } }
</style>
