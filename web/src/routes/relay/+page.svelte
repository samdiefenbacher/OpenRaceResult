<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Destination } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import Icon from '#lib/Icon.svelte';

	let dests = $state<Destination[]>([]);
	let placeholders = $state<string[]>([]);
	let editing = $state<Destination | null>(null);
	let headersText = $state('');
	let err = $state('');
	let results = $state<Record<number, { ok: boolean; text: string }>>({});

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
				if (editing?.id === d.id) editing = null;
			} else {
				const r = await api.post<Record<string, unknown>>(`/api/destinations/${d.id}/${what}`);
				results[d.id] =
					what === 'test' ? (r.ok ? { ok: true, text: 'Test result delivered.' } : { ok: false, text: `Test failed: ${r.error}` })
					: what === 'retry' ? { ok: true, text: `Retrying ${r.requeued} failed results.` }
					: { ok: true, text: `Sending all ${r.queued} passings again.` };
			}
			await load();
		} catch (x) {
			results[d.id] = { ok: false, text: (x as Error).message };
		}
	}

	const stats = (d: Destination) => live.deliveries[d.id] ?? d.stats;
	function health(d: Destination): [string, string] {
		const s = stats(d);
		if (!d.enabled) return ['', 'Paused'];
		if (s?.failed) return ['bad', 'Needs attention'];
		if (s?.pending) return ['warn', 'Sending'];
		return ['ok', 'Up to date'];
	}
</script>

<div class="page">
	<div class="page-head">
		<div>
			<h1>Result sharing</h1>
			<p>Send results to your website, results platform or any service with an HTTP endpoint. Results are saved on this computer first. If the internet drops, they're sent in order when it comes back.</p>
		</div>
		<button class="btn btn-primary" onclick={() => edit(blank())}><Icon name="plus" />Add destination</button>
	</div>

	<div class="split">
		<div class="stack">
			{#each dests as d (d.id)}
				<section class="card">
					<div class="card-head">
						<div class="title">
							<h2>{d.name}</h2>
							<span class={['badge', health(d)[0]]}><span class="pip"></span>{health(d)[1]}</span>
						</div>
						<div class="row">
							<button class="btn btn-default btn-sm" onclick={() => act(d, 'test')}>Send test</button>
							<button class="btn btn-quiet btn-sm" onclick={() => edit(d)}>Edit</button>
						</div>
					</div>
					<div class="card-body stack">
						<p class="url"><span class="badge">{d.kind === 'webhook' ? 'JSON webhook' : 'URL per result'}</span> <span class="mono">{d.method} {d.url}</span></p>
						<dl class="counts">
							<div><dt>Delivered</dt><dd>{stats(d)?.delivered ?? 0}</dd></div>
							<div><dt>Waiting</dt><dd>{stats(d)?.pending ?? 0}</dd></div>
							<div><dt>Failed</dt><dd class={{ bad: !!stats(d)?.failed }}>{stats(d)?.failed ?? 0}</dd></div>
							<div><dt>Skipped</dt><dd>{stats(d)?.skipped ?? 0}</dd></div>
						</dl>
						{#if stats(d)?.last_error}<p class="small err">Last error: {stats(d)?.last_error}</p>{/if}
						{#if results[d.id]}<p class="small" style:color={results[d.id].ok ? 'var(--ok)' : 'var(--bad)'}>{results[d.id].text}</p>{/if}
					</div>
					<div class="card-foot row">
						<button class="btn btn-default btn-sm" onclick={() => act(d, 'retry')} disabled={!stats(d)?.failed}>Retry failed</button>
						<button class="btn btn-quiet btn-sm" onclick={() => act(d, 'backfill')}>Send everything again</button>
						<span class="grow"></span>
						<button class="btn btn-danger btn-sm" onclick={() => act(d, 'delete')}>Delete</button>
					</div>
				</section>
			{:else}
				<section class="card"><p class="empty"><b>No destinations yet</b>Results are still saved on this computer. Add a destination to start sending them.</p></section>
			{/each}
		</div>

		<div class="stack">
			{#if editing}
				<section class="card">
					<div class="card-head"><h2>{editing.id ? 'Edit destination' : 'New destination'}</h2><button class="btn btn-quiet btn-sm" onclick={() => (editing = null)}>Cancel</button></div>
					<form class="card-body stack" onsubmit={save}>
						<div class="segmented" role="group" aria-label="Format">
							<button type="button" aria-pressed={editing.kind === 'webhook'} onclick={() => editing && ((editing.kind = 'webhook'), (editing.method = 'POST'))}>JSON webhook</button>
							<button type="button" aria-pressed={editing.kind === 'template'} onclick={() => editing && ((editing.kind = 'template'), (editing.method = 'GET'))}>URL per result</button>
						</div>
						<p class="hint">{editing.kind === 'webhook' ? 'Batches of results are POSTed as JSON, signed with your secret.' : 'One request per result, with values filled into the URL.'}</p>
						<label class="field"><span>Name</span><input class="input" bind:value={editing.name} placeholder="Results website" /></label>
						<label class="field"><span>URL</span><input class="input mono" bind:value={editing.url} placeholder={editing.kind === 'webhook' ? 'https://example.com/timing' : 'https://example.com/save?bib={bib}&time={elapsed}'} /></label>
						<div class="cols-2">
							<label class="field"><span>Method</span>
								<select class="input" bind:value={editing.method}>
									{#if editing.kind === 'template'}<option>GET</option>{/if}
									<option>POST</option><option>PUT</option>
								</select>
							</label>
							{#if editing.kind === 'webhook'}
								<label class="field"><span>Results per request</span><input class="input" type="number" min="1" max="500" bind:value={editing.batch_size} /></label>
							{/if}
						</div>
						{#if editing.kind === 'webhook'}
							<label class="field"><span>Signing secret</span><input class="input mono" bind:value={editing.secret} placeholder="Optional" /><span class="hint">Your server can check the X-ORR-Signature header with it.</span></label>
						{:else if editing.method !== 'GET'}
							<label class="field"><span>Request body</span><textarea class="input" bind:value={editing.body} placeholder={'{"bib":"{bib}","time":"{elapsed}"}'}></textarea></label>
						{/if}
						<label class="field"><span>Extra headers</span><textarea class="input" bind:value={headersText} placeholder="Authorization: Bearer your-token"></textarea><span class="hint">One per line.</span></label>
						<label class="check"><input type="checkbox" bind:checked={editing.only_known} /> Only send chips that belong to a rider</label>
						<label class="check"><input type="checkbox" bind:checked={editing.enabled} /> Sending is on</label>
						{#if editing.kind === 'template'}
							<div class="hint">Values you can use: {#each placeholders as p}<code>{p}</code> {/each}</div>
						{/if}
						{#if err}<p class="small err">{err}</p>{/if}
						<button class="btn btn-primary" type="submit">Save destination</button>
					</form>
				</section>
			{:else}
				<section class="card">
					<div class="card-head"><h2>How delivery works</h2></div>
					<ul class="card-body how">
						<li>A <b>2xx</b> response marks results as delivered.</li>
						<li>Network errors and <b>5xx</b> responses are retried automatically, waiting longer each time (up to 2 minutes).</li>
						<li>Other <b>4xx</b> responses are held as failed until you choose Retry failed.</li>
						<li>Each batch has an <code>Idempotency-Key</code> that stays the same on retries, so your server can ignore duplicates.</li>
					</ul>
					<div class="card-foot small"><a class="link" href="https://github.com/samdiefenbacher/OpenRaceResult/blob/main/docs/RELAY.md" target="_blank" rel="noreferrer">Payload format and signature checking</a></div>
				</section>
			{/if}
		</div>
	</div>
</div>

<style>
	.split { display: grid; grid-template-columns: minmax(0, 1fr) 380px; gap: 16px; align-items: start; }
	.title { display: flex; align-items: center; gap: 10px; min-width: 0; }
	.url { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; overflow-wrap: anywhere; font-size: 13px; color: var(--ink-2); }
	.counts { margin: 0; display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); border: 1px solid var(--line); border-radius: var(--r); }
	.counts div { padding: 10px 12px; border-right: 1px solid var(--line); }
	.counts div:last-child { border-right: 0; }
	.counts dt { font-size: 12px; color: var(--ink-3); }
	.counts dd { margin: 0; font: 600 20px/1.3 var(--sans); color: var(--ink); }
	.counts dd.bad, .err { color: var(--bad); }
	.how { margin: 0; padding-left: 34px; display: grid; gap: 8px; color: var(--ink-2); }
	code { font: 400 12px/1 var(--mono); background: var(--hover); padding: 2px 5px; border-radius: 4px; }
	.link { color: var(--brand-ink); font-weight: 500; }
	.link:hover { text-decoration: underline; }
	@media (max-width: 1080px) { .split { grid-template-columns: minmax(0, 1fr); } }
	@media (max-width: 560px) { .counts { grid-template-columns: repeat(2, minmax(0, 1fr)); } .counts div:nth-child(2) { border-right: 0; } .counts div:nth-child(-n + 2) { border-bottom: 1px solid var(--line); } }
</style>
