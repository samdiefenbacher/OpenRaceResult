<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { api, type Found, type Settings } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import Icon from '#lib/Icon.svelte';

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
	const connected = $derived(live.status?.state === 'connected');

	type Item = { label: string; value: string; tone?: 'ok' | 'bad' | 'warn' };
	const yesNo = (b: boolean | undefined, goodWhen = true): Item['tone'] => (b === undefined ? undefined : b === goodWhen ? 'ok' : 'bad');
	const show = (b?: boolean) => (b === undefined ? '–' : b ? 'Yes' : 'No');

	const power = $derived<Item[]>([
		{ label: 'Power', value: show(d?.has_power), tone: yesNo(d?.has_power) },
		{ label: 'Battery', value: d ? `${d.battery_charge}%` : '–', tone: d ? (d.battery_charge < 20 ? 'bad' : d.battery_charge < 40 ? 'warn' : 'ok') : undefined },
		{ label: 'External power', value: d?.external_12v ? `${d.external_12v.toFixed(2)} V` : '–' },
		{ label: 'Reader healthy', value: show(d?.reader_healthy), tone: yesNo(d?.reader_healthy) },
		{ label: 'Timing mode', value: d ? (d.operation_mode ? 'Operation' : 'Test') : '–', tone: d ? (d.operation_mode ? 'ok' : 'warn') : undefined },
		{ label: 'Standby', value: show(d?.in_standby), tone: yesNo(d?.in_standby, false) },
		{ label: 'Temperature', value: d?.board_temp != null ? `${d.board_temp} °C` : '–' },
		{ label: 'File number', value: d ? String(d.file_number) : '–' }
	]);
	const loop = $derived<Item[]>([
		{ label: 'Loop connected', value: show(d?.loop_connected), tone: yesNo(d?.loop_connected) },
		{ label: 'Loop channel', value: d?.loop_channel || '–' },
		{ label: 'Loop ID', value: d?.loop_id || '–' },
		{ label: 'Loop under power', value: show(d?.loop_under_power), tone: yesNo(d?.loop_under_power, false) },
		{ label: 'GPS fix', value: show(d?.gps_fix), tone: d ? (d.gps_fix ? 'ok' : 'warn') : undefined },
		{ label: 'Clock source', value: d?.time_source || '–' }
	]);
	const loopPower = $derived(d?.loop_power && !isNaN(+d.loop_power) ? Math.min(100, +d.loop_power) : null);

	async function detect() {
		scanning = true;
		found = null;
		try {
			found = (await api.post<{ found: Found[] }>('/api/detect', { lan })).found;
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

<div class="page">
	<div class="page-head">
		<div>
			<h1>Timing box</h1>
			<p>Status is read from the box every 5 seconds while connected.</p>
		</div>
	</div>

	<section class="card summary">
		<div>
			<span class="muted small">Connection</span>
			<p class="strong">{connected ? 'Connected' : live.status?.state === 'connecting' ? 'Connecting' : live.status?.state === 'error' ? 'Connection problem' : 'Not connected'}</p>
			<span class="muted small">{live.status?.error || live.status?.detail || 'Press Connect to start reading.'}</span>
		</div>
		<div><span class="muted small">Port</span><p class="strong">{live.status?.source || '–'}</p></div>
		<div><span class="muted small">Firmware</span><p class="strong">{live.status?.firmware || '–'}</p><span class="muted small">{live.status?.protocol ? 'Protocol ' + live.status.protocol : ''}</span></div>
		<div><span class="muted small">Box clock</span><p class="strong mono">{live.status?.device_time || '–'}</p></div>
	</section>

	{#if d?.errors?.length}
		<div class="notice bad gap">The box reports: {d.errors.join(', ')}.</div>
	{/if}

	<div class="cols">
		<section class="card">
			<div class="card-head"><h2>Power and reader</h2><span class="sub">{live.status?.status_at ? 'Updated ' + new Date(live.status.status_at).toLocaleTimeString() : 'No status yet'}</span></div>
			<dl class="facts">
				{#each power as it}
					<div><dt>{it.label}</dt><dd>{#if it.tone}<span class="dot {it.tone}"></span>{/if}{it.value}</dd></div>
				{/each}
			</dl>
		</section>

		<section class="card">
			<div class="card-head">
				<h2>Loop and antennas</h2>
				<span class={['badge', d?.active_connected ? 'ok' : '']}>{d?.active_connected ? 'Loop extension connected' : 'No loop extension'}</span>
			</div>
			<div class="card-body loop-power">
				<div class="row"><span class="small muted grow">Loop power</span><span class="strong">{loopPower ?? '–'}{loopPower != null ? '%' : ''}</span></div>
				<div class="meter"><i style:width="{loopPower ?? 0}%"></i></div>
			</div>
			<dl class="facts">
				{#each loop as it}
					<div><dt>{it.label}</dt><dd>{#if it.tone}<span class="dot {it.tone}"></span>{/if}{it.value}</dd></div>
				{/each}
				<div class="wide">
					<dt>Antennas</dt>
					<dd class="ants">
						{#each d?.antennas ?? [] as on, i}
							<span class={['ant', { on }]} title="Antenna {i + 1} {on ? 'connected' : 'not connected'}">{i + 1}</span>
						{:else}<span class="faint">Not reported</span>{/each}
					</dd>
				</div>
			</dl>
			{#if d?.fields?.length || live.status?.active_status?.length}
				<details class="card-foot">
					<summary class="small muted">Raw status values</summary>
					<p class="mono small raw">{d?.fields?.map((f, i) => `${i}=${f}`).join('  ')}</p>
					{#if live.status?.active_status?.length}<p class="mono small raw">GETACTIVESTATUS {live.status.active_status.join(';')}</p>{/if}
				</details>
			{/if}
		</section>
	</div>

	<section class="card gap-top">
		<div class="card-head">
			<div><h2>Find timing boxes</h2><p class="sub">Checks every USB serial port for a box that answers. The port already in use is skipped.</p></div>
			<div class="row">
				<label class="check small"><input type="checkbox" bind:checked={lan} /> Also search the local network</label>
				<button class="btn btn-default" onclick={detect} disabled={scanning}><Icon name="scan" />{scanning ? 'Searching…' : 'Search'}</button>
			</div>
		</div>
		{#if found && found.length === 0}
			<p class="empty"><b>No boxes found</b>Check the USB cable, and close any other timing software that might have the port open.</p>
		{:else if found}
			<div class="table-wrap">
				<table>
					<thead><tr><th>Address</th><th>Type</th><th>Status</th><th>Firmware</th><th>First reply</th><th></th></tr></thead>
					<tbody>
						{#each found as f}
							<tr>
								<td class="strong mono">{f.address}</td>
								<td>{f.source === 'serial' ? 'USB serial' : 'Network'}</td>
								<td>{#if f.speaks_protocol}<span class="badge ok">Timing box</span>{:else}<span class="badge">No answer</span>{/if}</td>
								<td>{f.firmware ?? ''}</td>
								<td class="mono muted first">{f.lines[0] ?? ''}</td>
								<td class="actions"><button class="btn btn-primary btn-sm" onclick={() => use(f)}>Connect</button></td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</section>

	<section class="card gap-top">
		<div class="card-head">
			<div><h2>Raw data</h2><p class="sub">Every line to and from the box. Also saved to raw.log in the data folder.</p></div>
			<label class="check small"><input type="checkbox" bind:checked={follow} /> Scroll with new lines</label>
		</div>
		<div class="console" bind:this={consoleEl}>
			{#each live.raw as l}
				<div class={['ln', l.dir]}><span class="t">{new Date(l.at).toLocaleTimeString([], { hour12: false })}</span><span class="d">{l.dir === 'rx' ? 'in' : 'out'}</span><span>{l.line}</span></div>
			{:else}
				<p class="faint pad">Nothing received yet.</p>
			{/each}
		</div>
		<form class="cmd card-foot" onsubmit={send}>
			<input class="input mono" bind:value={cmd} placeholder="Send a command to the box, for example GETSTATUS" />
			<button class="btn btn-default" type="submit"><Icon name="send" />Send</button>
		</form>
		{#if cmdErr}<p class="small pad" style="color:var(--bad)">{cmdErr}</p>{/if}
	</section>
</div>

<style>
	.summary { display: grid; grid-template-columns: 1.4fr 1fr 1fr 1fr; margin-bottom: 16px; }
	.summary > div { padding: 16px 18px; border-right: 1px solid var(--line); display: grid; gap: 2px; align-content: start; min-width: 0; }
	.summary > div:last-child { border-right: 0; }
	.summary p { font-size: 15px; overflow-wrap: anywhere; }
	.gap { margin-bottom: 16px; }
	.gap-top { margin-top: 16px; }
	.cols { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; align-items: start; }
	.facts { margin: 0; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
	.facts > div { padding: 11px 16px; border-bottom: 1px solid var(--line); display: grid; gap: 2px; }
	.facts > div:nth-child(odd):not(.wide) { border-right: 1px solid var(--line); }
	.facts .wide { grid-column: 1 / -1; border-bottom: 0; }
	.facts dt { font-size: 12.5px; color: var(--ink-3); }
	.facts dd { margin: 0; color: var(--ink); font-weight: 500; display: flex; align-items: center; gap: 7px; }
	.dot { width: 8px; height: 8px; border-radius: 50%; flex: none; }
	.dot.ok { background: var(--ok); }
	.dot.warn { background: var(--warn); }
	.dot.bad { background: var(--bad); }
	.loop-power { display: grid; gap: 8px; border-bottom: 1px solid var(--line); }
	.meter { height: 8px; border-radius: 4px; background: var(--hover); overflow: hidden; }
	.meter i { display: block; height: 100%; background: var(--brand); border-radius: 4px; transition: width 400ms ease; }
	.ants { gap: 4px; flex-wrap: wrap; }
	.ant { width: 26px; height: 26px; display: grid; place-items: center; border-radius: var(--r-sm); background: var(--hover); color: var(--ink-4); font-size: 12px; font-weight: 500; }
	.ant.on { background: var(--ok-soft); color: var(--ok); }
	.raw { overflow-wrap: anywhere; margin-top: 8px; color: var(--ink-3); }
	summary { cursor: pointer; }
	.first { max-width: 320px; overflow: hidden; text-overflow: ellipsis; }
	.console { height: 280px; overflow-y: auto; padding: 8px 0; background: var(--sunken); font: 400 12.5px/1.65 var(--mono); }
	.ln { display: grid; grid-template-columns: 72px 34px 1fr; gap: 8px; padding: 0 16px; color: var(--ink-2); overflow-wrap: anywhere; }
	.ln.tx { color: var(--brand-ink); }
	.ln .t, .ln .d { color: var(--ink-4); }
	.pad { padding: 10px 16px; }
	.cmd { display: flex; gap: 8px; }
	@media (max-width: 960px) {
		.cols { grid-template-columns: minmax(0, 1fr); }
		.summary { grid-template-columns: 1fr 1fr; }
		.summary > div:nth-child(2) { border-right: 0; }
		.summary > div:nth-child(-n + 2) { border-bottom: 1px solid var(--line); }
	}
</style>
