<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { api, fmtClock, who, type Passing, type Settings } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import Icon from '#lib/Icon.svelte';

	const PAGE = 200;

	let settings = $state<Settings | null>(null);
	let reads = $state<Passing[]>([]);
	let total = $state(0);
	let loading = $state(false);
	let error = $state('');
	let open = $state<number | null>(null);

	let search = $state('');
	let kind = $state('');
	let point = $state('');
	let from = $state('');
	let to = $state('');

	const filtered = $derived(!!(search.trim() || kind || point || from || to));
	const points = $derived.by(() => {
		if (!settings) return [];
		const names = [settings.timing_point, ...settings.loop_points.map((l) => l.name), settings.loop_default];
		return [...new Set(names.filter(Boolean))];
	});

	function params(extra: Record<string, string> = {}) {
		const p = new URLSearchParams();
		if (search.trim()) p.set('q', search.trim());
		if (kind) p.set('kind', kind);
		if (point) p.set('point', point);
		if (from) p.set('from', from);
		if (to) p.set('to', to);
		for (const [k, v] of Object.entries(extra)) p.set(k, v);
		return p.toString();
	}

	async function load(more = false) {
		loading = true;
		error = '';
		try {
			const extra: Record<string, string> = { limit: String(PAGE) };
			if (more && reads.length) extra.before = String(reads[reads.length - 1].id);
			const r = await api.get<{ reads: Passing[]; total: number }>(`/api/reads?${params(extra)}`);
			reads = more ? [...reads, ...r.reads] : r.reads;
			total = r.total;
		} catch (e) {
			error = (e as Error).message;
		} finally {
			loading = false;
		}
	}

	onMount(async () => {
		settings = await api.get<Settings>('/api/settings');
	});

	// Reload when a filter changes (search waits for typing to pause).
	let timer: ReturnType<typeof setTimeout>;
	$effect(() => {
		search; kind; point; from; to;
		clearTimeout(timer);
		timer = setTimeout(() => untrack(() => load()), 250);
	});

	// New reads appear at the top while no filter is set.
	$effect(() => {
		const id = live.fresh;
		untrack(() => {
			if (!id || filtered || reads.some((r) => r.id === id)) return;
			const p = live.passings.find((x) => x.id === id);
			if (p && (!reads.length || p.id > reads[0].id)) {
				reads = [p, ...reads];
				total += 1;
			}
		});
	});

	function clear() {
		search = kind = point = from = to = '';
	}

	function when(iso: string) {
		const d = new Date(iso);
		const today = new Date().toDateString() === d.toDateString();
		return today ? fmtClock(iso) : `${d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' })} ${fmtClock(iso)}`;
	}

	const kindLabel = (p: Passing) => (p.flag === 'repeat' ? 'Repeat read' : p.flag === 'assign' ? 'Chip assignment' : 'Race passing');
</script>

<div class="page">
	<div class="page-head">
		<div>
			<h1>Chip reads</h1>
			<p>Every read from the timing box, kept as a record. Repeat reads and chip assignments are listed too, but they never count toward run times or get sent to destinations.</p>
		</div>
		<a class="btn btn-default" href="/api/reads.csv?{params()}" download><Icon name="download" />Export {filtered ? 'filtered reads' : 'all reads'}</a>
	</div>

	<section class="card">
		<div class="filters">
			<label class="search">
				<Icon name="search" />
				<input class="input" placeholder="Chip code, bib or rider name" bind:value={search} aria-label="Search reads" />
			</label>
			<select class="input" bind:value={kind} aria-label="Type of read">
				<option value="">All types</option>
				<option value="race">Race passings</option>
				<option value="repeat">Repeat reads</option>
				<option value="assign">Chip assignments</option>
			</select>
			<select class="input" bind:value={point} aria-label="Timing point">
				<option value="">All timing points</option>
				{#each points as p}<option>{p}</option>{/each}
			</select>
			<label class="range"><span>From</span><input class="input" type="datetime-local" step="1" bind:value={from} /></label>
			<label class="range"><span>To</span><input class="input" type="datetime-local" step="1" bind:value={to} /></label>
			{#if filtered}<button class="btn btn-quiet btn-sm" onclick={clear}>Clear filters</button>{/if}
		</div>
		<div class="count small muted">
			{#if error}<span style="color:var(--bad)">{error}</span>
			{:else}Showing {reads.length.toLocaleString()} of {total.toLocaleString()} {filtered ? 'matching ' : ''}reads{/if}
		</div>
		<div class="table-wrap">
			<table>
				<thead>
					<tr><th class="exp"></th><th>Time</th><th>Point</th><th>Type</th><th>Chip</th><th>Rider</th><th>Box</th><th class="num">Read no.</th><th class="num">Loop</th><th class="num">Hits</th><th class="num">Signal</th><th class="num">Battery</th></tr>
				</thead>
				<tbody>
					{#each reads as p (p.id)}
						<tr class={{ arrived: p.id === live.fresh && !filtered, flagged: !!p.flag, opened: open === p.id }} onclick={() => (open = open === p.id ? null : p.id)}>
							<td class="exp"><button class="chev" aria-label="Show details" aria-expanded={open === p.id}><Icon name="chevron" size={14} /></button></td>
							<td class="mono">{when(p.timestamp)}</td>
							<td>{p.timing_point} {#if p.detail.stored}<span class="badge" title="Recorded by the loop and read out of the chip at the box">Stored</span>{/if}</td>
							<td>{#if p.flag}<span class="badge">{p.flag === 'repeat' ? 'Repeat' : 'Assignment'}</span>{:else}<span class="badge ok">Passing</span>{/if}</td>
							<td><button class="chip mono" title="Show every read of this chip" onclick={(e) => { e.stopPropagation(); search = p.transponder; }}>{p.transponder}</button></td>
							<td>{#if p.participant}{who(p.participant)} <span class="muted">#{p.participant.bib}</span>{:else}<span class="faint">Unassigned</span>{/if}</td>
							<td class="muted">{p.detail.box_id ?? ''}</td>
							<td class="num muted">{p.detail.passing_no || ''}</td>
							<td class="num">{p.detail.loop_id || ''}</td>
							<td class="num">{p.detail.hits || ''}</td>
							<td class="num">{p.detail.rssi ? p.detail.rssi.toFixed(1) + ' dBm' : ''}</td>
							<td class="num">{p.detail.battery ? p.detail.battery.toFixed(2) + ' V' : ''}</td>
						</tr>
						{#if open === p.id}
							<tr class="detail">
								<td></td>
								<td colspan="11">
									<dl>
										<div><dt>Type</dt><dd>{kindLabel(p)}</dd></div>
										<div><dt>Read time</dt><dd class="mono">{new Date(p.timestamp).toLocaleString()}</dd></div>
										<div><dt>Box reported</dt><dd class="mono">{p.detail.date} {p.detail.time}</dd></div>
										<div><dt>Received</dt><dd class="mono">{new Date(p.received_at).toLocaleString()}</dd></div>
										<div><dt>Source</dt><dd>{p.source}</dd></div>
										<div><dt>File</dt><dd>{p.detail.file_number || '–'}</dd></div>
										<div><dt>Wake-up count</dt><dd>{p.detail.wakeup_counter || '–'}</dd></div>
										<div><dt>Temperature</dt><dd>{p.detail.temperature ? p.detail.temperature + ' °C' : '–'}</dd></div>
									</dl>
									{#if p.raw}<p class="raw mono">{p.raw}</p>{/if}
								</td>
							</tr>
						{/if}
					{:else}
						<tr><td colspan="12" class="empty">
							{#if loading}Loading reads…{:else if filtered}<b>No reads match these filters</b>Try a wider time range or clear the filters.{:else}<b>No chip reads yet</b>Reads from the timing box appear here as soon as it's connected.{/if}
						</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
		{#if reads.length < total}
			<div class="card-foot more">
				<button class="btn btn-default" onclick={() => load(true)} disabled={loading}>{loading ? 'Loading…' : `Show ${Math.min(PAGE, total - reads.length).toLocaleString()} older reads`}</button>
			</div>
		{/if}
	</section>
</div>

<style>
	.filters { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 8px; padding: 12px 16px; border-bottom: 1px solid var(--line); }
	.filters select { width: auto; min-width: 150px; }
	.search { position: relative; flex: 1 1 240px; max-width: 340px; color: var(--ink-3); }
	.search :global(svg) { position: absolute; left: 11px; top: 50%; transform: translateY(-50%); }
	.search .input { padding-left: 34px; }
	.range { display: flex; align-items: center; gap: 6px; font-size: 12.5px; color: var(--ink-3); }
	.range .input { width: auto; }
	.count { padding: 8px 16px; border-bottom: 1px solid var(--line); background: var(--sunken); }
	tbody tr:not(.detail) { cursor: pointer; }
	tr.flagged td { color: var(--ink-3); }
	tr.opened td { background: var(--hover); }
	.exp { width: 36px; padding-right: 0; }
	.chev { display: grid; place-items: center; width: 22px; height: 22px; border: 0; border-radius: var(--r-sm); background: transparent; color: var(--ink-4); transition: transform var(--t); }
	.chev[aria-expanded='true'] { transform: rotate(90deg); color: var(--ink); }
	.chip { border: 0; background: transparent; padding: 0; color: var(--brand-ink); cursor: pointer; }
	.chip:hover { text-decoration: underline; }
	.detail td { background: var(--sunken); white-space: normal; }
	.detail:hover td { background: var(--sunken); }
	dl { margin: 4px 0 10px; display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px 20px; }
	dt { font-size: 12px; color: var(--ink-3); }
	dd { margin: 0; color: var(--ink); }
	.raw { padding: 8px 10px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--r-sm); font-size: 12.5px; overflow-wrap: anywhere; color: var(--ink-2); }
	.more { display: flex; justify-content: center; }
</style>
