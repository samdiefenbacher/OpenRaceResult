<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Destination } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';

	let dests = $state<Destination[]>([]);
	let placeholders = $state<string[]>([]);
	let editing = $state<Destination | null>(null);
	let headersText = $state('');
	let err = $state('');
	let results = $state<Record<number, string>>({});

	const blank = (): Destination => ({
		id: 0, name: '', kind: 'webhook', url: '', method: 'POST', headers: {}, secret: '', body: '',
		batch_size: 50, only_known: false, enabled: true
	});

	async function load() {
		const r = await api.get<{ destinations: Destination[]; placeholders: string[] }>('/api/destinations');
		dests = r.destinations;
		placeholders = r.placeholders;
	}
	onMount(load);

	function edit(d: Destination) {
		editing = { ...d, headers: { ...d.headers } };
		headersText = Object.entries(d.headers).map(([k, v]) => `${k}: ${v}`).join('\n');
		err = '';
	}

	async function save(e: Event) {
		e.preventDefault();
		if (!editing) return;
		err = '';
		const headers: Record<string, string> = {};
		for (const line of headersText.split('\n')) {
			const i = line.indexOf(':');
			if (i > 0) headers[line.slice(0, i).trim()] = line.slice(i + 1).trim();
		}
		try {
			const body = { ...editing, headers };
			if (editing.id) await api.put(`/api/destinations/${editing.id}`, body);
			else await api.post('/api/destinations', body);
			editing = null;
			await load();
		} catch (x) {
			err = (x as Error).message;
		}
	}

	async function act(d: Destination, what: 'test' | 'retry' | 'backfill' | 'delete') {
		try {
			if (what === 'delete') {
				await api.del(`/api/destinations/${d.id}`);
			} else {
				const r = await api.post<Record<string, unknown>>(`/api/destinations/${d.id}/${what}`);
				results[d.id] =
					what === 'test' ? (r.ok ? 'Test delivered' : `Test failed: ${r.error}`)
					: what === 'retry' ? `Requeued ${r.requeued} failed`
					: `Queued ${r.queued} passings to resend`;
			}
			await load();
		} catch (x) {
			results[d.id] = (x as Error).message;
		}
	}

	const stats = (d: Destination) => live.deliveries[d.id] ?? d.stats;

	const sample = `{
  "type": "passings",
  "delivery_id": "d1-p41-42",
  "sent_at": "2026-06-14T10:00:48.1Z",
  "event_name": "Hill Bomb 2026",
  "timing_point": "Finish",
  "passings": [{
    "id": 42,
    "transponder": "KCBKM93",
    "timestamp": "2026-06-14T10:00:47.312Z",
    "timing_point": "Finish",
    "bib": "12",
    "participant": { "bib": "12", "first_name": "Ada", "last_name": "Lovelace", "category": "Open" },
    "device": "A-4476", "hits": 9, "rssi": -51.2,
    "run": { "start": "2026-06-14T10:00:00Z", "elapsed_ms": 47312, "run_no": 1 }
  }]
}`;
</script>

<div class="rail"><span class="idx">04</span><span>Relay</span><span class="meta">{dests.length} destinations</span></div>

<header class="page-head">
	<h1>Send <em>results</em></h1>
	<p>Every passing is saved to a local outbox first, then pushed to each destination in order. If the hill has no signal, deliveries wait and retry with backoff until they go through.</p>
</header>

<div class="layout">
	<div class="grid">
		{#each dests as d (d.id)}
			<section class="panel">
				<div class="ph">
					<span><i class={['dot', { on: d.enabled && !stats(d)?.failed, bad: !!stats(d)?.failed }]}></i> <b>{d.name}</b> · {d.kind}</span>
					<span class="end">
						<button class="btn btn-ghost btn-sm" onclick={() => act(d, 'test')}>Test</button>
						<button class="btn btn-ghost btn-sm" onclick={() => edit(d)}>Edit</button>
					</span>
				</div>
				<div class="pb grid">
					<p class="mono url">{d.method} {d.url}</p>
					<div class="ruled counts">
						<div><span class="label">Delivered</span><b>{stats(d)?.delivered ?? 0}</b></div>
						<div><span class="label">Pending</span><b>{stats(d)?.pending ?? 0}</b></div>
						<div><span class="label">Failed</span><b class={{ bad: !!stats(d)?.failed }}>{stats(d)?.failed ?? 0}</b></div>
						<div><span class="label">Skipped</span><b>{stats(d)?.skipped ?? 0}</b></div>
					</div>
					{#if stats(d)?.last_error}<p class="fine err">Last error: {stats(d)?.last_error}</p>{/if}
					{#if results[d.id]}<p class="fine">{results[d.id]}</p>{/if}
					<div class="row">
						<button class="btn btn-secondary btn-sm" onclick={() => act(d, 'retry')} disabled={!stats(d)?.failed}>Retry failed</button>
						<button class="btn btn-secondary btn-sm" onclick={() => act(d, 'backfill')}>Resend everything</button>
						<span class="spacer"></span>
						<button class="btn btn-danger btn-sm" onclick={() => act(d, 'delete')}>Delete</button>
					</div>
				</div>
			</section>
		{:else}
			<section class="panel"><p class="empty">No destinations yet. Passings are still stored locally; add a destination to start relaying them.</p></section>
		{/each}
		<div><button class="btn btn-primary" onclick={() => edit(blank())}>Add destination</button></div>
	</div>

	<aside class="grid side">
		{#if editing}
			<section class="panel">
				<div class="ph"><span>{editing.id ? 'Edit destination' : 'New destination'}</span><button class="btn btn-ghost btn-sm" onclick={() => (editing = null)}>Cancel</button></div>
				<form class="pb grid" onsubmit={save}>
					<div class="seg" role="group" aria-label="Kind">
						<button type="button" aria-pressed={editing.kind === 'webhook'} onclick={() => editing && ((editing.kind = 'webhook'), (editing.method = 'POST'))}>Webhook (JSON)</button>
						<button type="button" aria-pressed={editing.kind === 'template'} onclick={() => editing && ((editing.kind = 'template'), (editing.method = 'GET'))}>URL template</button>
					</div>
					<label class="field"><span class="label">Name</span><input class="inp" bind:value={editing.name} placeholder="Results site" /></label>
					<label class="field"><span class="label">URL</span><input class="inp mono" bind:value={editing.url} placeholder={editing.kind === 'webhook' ? 'https://example.com/hooks/timing' : 'https://api.example.com/save?bib={bib}&time={elapsed}'} /></label>
					<div class="two">
						<label class="field"><span class="label">Method</span>
							<select class="inp" bind:value={editing.method}>
								{#if editing.kind === 'template'}<option>GET</option>{/if}
								<option>POST</option><option>PUT</option>
							</select>
						</label>
						{#if editing.kind === 'webhook'}
							<label class="field"><span class="label">Batch size</span><input class="inp mono" type="number" min="1" max="500" bind:value={editing.batch_size} /></label>
						{/if}
					</div>
					{#if editing.kind === 'webhook'}
						<label class="field"><span class="label">Signing secret (HMAC-SHA256)</span><input class="inp mono" bind:value={editing.secret} placeholder="optional" /></label>
					{:else if editing.method !== 'GET'}
						<label class="field"><span class="label">Body template</span><textarea class="inp" bind:value={editing.body} placeholder={'{"bib":"{bib}","time":"{elapsed}"}'}></textarea></label>
					{/if}
					<label class="field"><span class="label">Headers (one per line)</span><textarea class="inp" bind:value={headersText} placeholder="Authorization: Bearer …"></textarea></label>
					<label class="check"><input type="checkbox" bind:checked={editing.only_known} /> Only send chips assigned to a rider</label>
					<label class="check"><input type="checkbox" bind:checked={editing.enabled} /> Enabled</label>
					{#if editing.kind === 'template'}
						<p class="fine">Placeholders: {placeholders.join(' ')}</p>
					{/if}
					{#if err}<p class="fine err">{err}</p>{/if}
					<button class="btn btn-primary" type="submit">Save destination</button>
				</form>
			</section>
		{/if}
		<section class="panel">
			<div class="ph"><span>Webhook payload</span></div>
			<div class="pb grid">
				<p class="fine">POSTed as JSON. Headers: <span class="accent">Idempotency-Key</span> (stable across retries), <span class="accent">X-ORR-Signature</span> = sha256 HMAC of <span class="mono">timestamp + "." + body</span>, <span class="accent">X-ORR-Timestamp</span>. Any 2xx counts as delivered; 4xx parks the batch as failed; network errors and 5xx retry.</p>
				<pre class="code">{sample}</pre>
			</div>
		</section>
	</aside>
</div>

<style>
	.layout { display: grid; grid-template-columns: minmax(0, 1fr) 400px; gap: 16px; align-items: start; }
	.side { gap: 16px; }
	.url { font-size: 12.5px; color: var(--tx); overflow-wrap: anywhere; }
	.counts { grid-template-columns: repeat(4, 1fr); }
	.counts > div { padding: 8px 10px; display: grid; gap: 4px; }
	.counts b { font: 600 18px/1 var(--f-sans); color: var(--tx); font-variant-numeric: tabular-nums; }
	.counts b.bad, .err { color: var(--err); }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
	.code { margin: 0; padding: 10px; background: var(--bg); border: 1px solid var(--line); font: 400 11.5px/1.5 var(--f-mono); color: var(--t2); overflow-x: auto; }
	@media (max-width: 1000px) { .layout { grid-template-columns: minmax(0, 1fr); } }
</style>
