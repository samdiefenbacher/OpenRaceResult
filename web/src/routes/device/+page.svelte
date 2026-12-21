<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { api, type Found, type Settings } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';

	let settings = $state<Settings | null>(null);
	let found = $state<Found[] | null>(null);
	let scanning = $state(false);
	let lan = $state(false);
	let cmd = $state('');
	let cmdErr = $state('');
	let consoleEl = $state<HTMLDivElement>();
	let follow = $state(true);

	onMount(async () => {
		settings = await api.get<Settings>('/api/settings');
	});

	const d = $derived(live.status?.device);
	const yes = (b?: boolean) => (b === undefined ? '—' : b ? 'yes' : 'no');

	async function detect() {
		scanning = true;
		found = null;
		try {
			const r = await api.post<{ found: Found[] }>('/api/detect', { lan });
			found = r.found;
		} finally {
			scanning = false;
		}
	}

	async function use(f: Found) {
		if (!settings) return;
		const next = { ...settings, source_type: f.source, mode: f.speaks_protocol ? 'decoder' : 'listen' } as Settings;
		if (f.source === 'serial') next.serial_port = f.address;
		else next.tcp_address = f.address;
		settings = await api.put<Settings>('/api/settings', next);
		await api.post('/api/reader/start');
	}

	async function send(e: Event) {
		e.preventDefault();
		cmdErr = '';
		try {
			await api.post('/api/reader/command', { command: cmd });
			cmd = '';
		} catch (err) {
			cmdErr = (err as Error).message;
		}
	}

	$effect(() => {
		live.raw.length;
		if (follow && consoleEl) tick().then(() => consoleEl && (consoleEl.scrollTop = consoleEl.scrollHeight));
	});
</script>

<div class="rail"><span class="idx">02</span><span>Device</span><span class="meta">{live.status?.firmware ? 'fw ' + live.status.firmware : ''}</span></div>

<header class="page-head">
	<h1>Timing <em>box</em></h1>
	<p>Connect to an Active USB Timing Box or decoder over USB serial or the network. Status is polled every 5 seconds and doubles as the keep-alive.</p>
</header>

<div class="ruled overview">
	<div><span class="label">Link</span><b>{live.status?.state ?? '—'}</b><span class="fine">{live.status?.detail ?? ''}</span></div>
	<div><span class="label">Source</span><b class="mono sm">{live.status?.source || '—'}</b><span class="fine">{live.status?.error ?? ''}</span></div>
	<div><span class="label">Protocol · mode</span><b class="mono sm">{live.status?.protocol ?? '—'} · {live.status?.mode ?? '—'}</b><span class="fine">firmware {live.status?.firmware ?? '—'}</span></div>
	<div><span class="label">Device clock</span><b class="mono sm">{live.status?.device_time || '—'}</b><span class="fine">{d?.time_source ? 'source ' + d.time_source : ''}</span></div>
</div>

{#if d?.errors?.length}
	<div class="alert err" style="margin-top:12px"><b>Device errors:</b> {d.errors.join(' · ')} (flags {d.error_flags})</div>
{/if}

<div class="cols">
	<section class="panel">
		<div class="ph"><span><b>Power & reader</b></span><span>{live.status?.status_at ? new Date(live.status.status_at).toLocaleTimeString() : 'no status yet'}</span></div>
		<dl class="kv pb">
			<dt class="label">Power</dt><dd>{yes(d?.has_power)}</dd>
			<dt class="label">Battery</dt><dd class="mono">{d ? d.battery_charge + '%' : '—'}</dd>
			<dt class="label">External 12V</dt><dd class="mono">{d?.external_12v ? d.external_12v.toFixed(2) + ' V' : '—'}</dd>
			<dt class="label">Reader healthy</dt><dd>{yes(d?.reader_healthy)}</dd>
			<dt class="label">Operation mode</dt><dd>{yes(d?.operation_mode)}</dd>
			<dt class="label">Standby</dt><dd>{yes(d?.in_standby)}</dd>
			<dt class="label">Board / reader temp</dt><dd class="mono">{d?.board_temp ?? '—'} / {d?.reader_temp ?? '—'} °C</dd>
			<dt class="label">UHF frequency</dt><dd class="mono">{d?.uhf_frequency || '—'}</dd>
			<dt class="label">File number</dt><dd class="mono">{d?.file_number ?? '—'}</dd>
		</dl>
	</section>

	<section class="panel">
		<div class="ph"><span><b>Loop & antennas</b></span><span class={['tag', { hot: d?.active_connected }]}>{d?.active_connected ? 'active ext connected' : 'no active ext'}</span></div>
		<div class="pb grid">
			<div>
				<span class="label">Antennas</span>
				<div class="ants">
					{#each d?.antennas ?? [] as on, i}
						<span class={['ant', { on }]} title="Antenna {i + 1}: {on ? 'connected' : 'not connected'}">{i + 1}</span>
					{:else}
						<span class="fine">no antenna data (USB boxes have none)</span>
					{/each}
				</div>
			</div>
			<dl class="kv">
				<dt class="label">Loop channel</dt><dd class="mono">{d?.loop_channel || '—'}</dd>
				<dt class="label">Loop ID</dt><dd class="mono">{d?.loop_id || '—'}</dd>
				<dt class="label">Loop power</dt>
				<dd class="mono">
					{d?.loop_power || '—'}
					{#if d?.loop_power && !isNaN(+d.loop_power)}<span class="meter"><i style="width:{Math.min(100, +d.loop_power)}%"></i></span>{/if}
				</dd>
				<dt class="label">Loop connected</dt><dd>{yes(d?.loop_connected)}</dd>
				<dt class="label">Loop under power</dt><dd>{yes(d?.loop_under_power)}</dd>
				<dt class="label">GPS fix</dt><dd>{yes(d?.gps_fix)} {#if d?.latitude}<span class="fine">{d.latitude}, {d.longitude}</span>{/if}</dd>
			</dl>
			{#if live.status?.active_status?.length}
				<p class="fine">GETACTIVESTATUS: {live.status.active_status.join(';')}</p>
			{/if}
			{#if d?.fields?.length}
				<details><summary class="fine">Raw GETSTATUS fields ({d.fields.length})</summary><p class="fine raw">{d.fields.map((f: string, i: number) => `${i}=${f}`).join('  ')}</p></details>
			{/if}
		</div>
	</section>
</div>

<section class="panel" style="margin-top:16px">
	<div class="ph">
		<span><b>Detect devices</b></span>
		<span class="end">
			<label class="check"><input type="checkbox" bind:checked={lan} /> also scan network (port 3601)</label>
			<button class="btn btn-secondary btn-sm" onclick={detect} disabled={scanning}>{scanning ? 'Scanning…' : 'Scan'}</button>
		</span>
	</div>
	{#if found === null && !scanning}
		<p class="empty">Probes every serial port (and optionally your local network) with PING / GETSTATUS and lists what answers. The port in use is skipped.</p>
	{:else if scanning}
		<p class="empty">Scanning<span class="caret"></span></p>
	{:else if found && found.length === 0}
		<p class="empty">Nothing found. Check the USB cable and that no other app (e.g. the vendor software) has the port open.</p>
	{:else if found}
		<div class="tbl-wrap">
			<table>
				<thead><tr><th>Source</th><th>Address</th><th>Speaks protocol</th><th>Firmware</th><th>Replies</th><th></th></tr></thead>
				<tbody>
					{#each found as f}
						<tr>
							<td class="mono">{f.source}</td>
							<td class="mono strong">{f.address}</td>
							<td>{#if f.speaks_protocol}<span class="tag hot">yes</span>{:else}<span class="tag">no reply</span>{/if}</td>
							<td class="mono">{f.firmware ?? ''}</td>
							<td class="mono muted ell">{f.lines.slice(0, 3).join(' | ')}</td>
							<td><button class="btn btn-primary btn-sm" onclick={() => use(f)}>Use</button></td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</section>

<section class="panel" style="margin-top:16px">
	<div class="ph">
		<span><b>Raw console</b> · also saved to raw.log in the data folder</span>
		<span class="end"><label class="check"><input type="checkbox" bind:checked={follow} /> follow</label></span>
	</div>
	<div class="console" bind:this={consoleEl}>
		{#each live.raw as l}
			<div class="ln {l.dir}"><span class="t">{new Date(l.at).toLocaleTimeString([], { hour12: false })}</span><span class="d">{l.dir === 'rx' ? '←' : '→'}</span><span>{l.line}</span></div>
		{:else}
			<p class="fine" style="padding:12px">No traffic yet.</p>
		{/each}
	</div>
	<form class="cmd" onsubmit={send}>
		<span class="accent mono">›</span>
		<input class="inp mono" bind:value={cmd} placeholder="Send a command, e.g. GETSTATUS, GETTIME, PASSINGS" />
		<button class="btn btn-secondary btn-sm" type="submit">Send</button>
	</form>
	{#if cmdErr}<p class="fine" style="padding:0 12px 10px;color:var(--err)">{cmdErr}</p>{/if}
</section>

<style>
	.overview { grid-template-columns: repeat(4, minmax(0, 1fr)); }
	.overview > div { padding: 12px 14px; display: grid; gap: 6px; align-content: start; }
	.overview b { font: 600 18px/1.1 var(--f-sans); color: var(--tx); text-transform: capitalize; }
	.overview b.sm { font: 400 13px/1.3 var(--f-mono); text-transform: none; overflow-wrap: anywhere; }
	.cols { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; margin-top: 16px; }
	.kv { display: grid; grid-template-columns: 150px minmax(0, 1fr); gap: 9px 12px; margin: 0; font-size: 13px; align-items: center; }
	.kv dd { margin: 0; color: var(--tx); display: flex; align-items: center; gap: 10px; }
	.ants { display: flex; gap: 4px; margin-top: 8px; }
	.ant { width: 28px; height: 28px; display: grid; place-items: center; border: 1px solid var(--line-2); font: 400 11px/1 var(--f-mono); color: var(--t4); }
	.ant.on { background: var(--accent); border-color: var(--accent); color: var(--on-accent); }
	.meter { width: 90px; height: 6px; background: var(--s3); display: inline-block; }
	.meter i { display: block; height: 100%; background: var(--accent); }
	.raw { overflow-wrap: anywhere; margin-top: 6px; }
	summary { cursor: pointer; }
	.ell { max-width: 360px; overflow: hidden; text-overflow: ellipsis; }
	.console { height: 300px; overflow-y: auto; background: var(--bg); padding: 8px 0; font: 400 12px/1.6 var(--f-mono); }
	.ln { display: grid; grid-template-columns: 74px 16px 1fr; gap: 6px; padding: 0 12px; color: var(--t2); white-space: pre-wrap; overflow-wrap: anywhere; }
	.ln.tx { color: var(--accent); }
	.ln .t { color: var(--t4); }
	.cmd { display: flex; align-items: center; gap: 8px; padding: 10px 12px; border-top: 1px solid var(--line); }
	@media (max-width: 900px) { .overview { grid-template-columns: 1fr 1fr; } .cols { grid-template-columns: minmax(0, 1fr); } .kv { grid-template-columns: 130px 1fr; } }
</style>
