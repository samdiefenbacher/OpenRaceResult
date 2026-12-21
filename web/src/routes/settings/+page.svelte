<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Settings } from '#lib/api.ts';

	let s = $state<Settings | null>(null);
	let ports = $state<string[]>([]);
	let saved = $state('');
	let err = $state('');

	onMount(async () => {
		s = await api.get<Settings>('/api/settings');
		s.loop_points ??= [];
		await loadPorts();
	});

	async function loadPorts() {
		ports = (await api.get<{ ports: string[] }>('/api/ports')).ports;
	}

	async function save(e: Event, reconnect = false) {
		e.preventDefault();
		if (!s) return;
		err = '';
		saved = '';
		try {
			s = await api.put<Settings>('/api/settings', s);
			if (reconnect) await api.post('/api/reader/start');
			saved = reconnect ? 'Saved and reconnected' : 'Saved';
		} catch (x) {
			err = (x as Error).message;
		}
	}

	async function quit() {
		await api.post('/api/shutdown');
		saved = 'OpenRaceResult has stopped. You can close this tab.';
	}
</script>

<div class="rail"><span class="idx">05</span><span>Settings</span></div>

<header class="page-head">
	<h1>Set <em>up</em></h1>
	<p>Settings are stored in the local database. Changing the connection takes effect when you press Save & reconnect.</p>
</header>

{#if s}
	<form class="cols" onsubmit={(e) => save(e)}>
		<section class="panel">
			<div class="ph"><span><b>Event</b></span></div>
			<div class="pb grid">
				<label class="field"><span class="label">Event name</span><input class="inp" bind:value={s.event_name} /></label>
				<div class="two">
					<label class="field"><span class="label">Event date</span><input class="inp mono" type="date" bind:value={s.event_date} /></label>
					<label class="field"><span class="label">Time zone</span><input class="inp mono" bind:value={s.timezone} placeholder="local (e.g. America/New_York)" /></label>
				</div>
				<p class="fine">Boxes without GPS report times as day offsets (0000-00-00). They are placed on this date.</p>
			</div>
		</section>

		<section class="panel">
			<div class="ph"><span><b>Connection</b></span></div>
			<div class="pb grid">
				<div class="seg" role="group" aria-label="Source">
					<button type="button" aria-pressed={s.source_type === 'serial'} onclick={() => s && (s.source_type = 'serial')}>USB serial</button>
					<button type="button" aria-pressed={s.source_type === 'tcp'} onclick={() => s && (s.source_type = 'tcp')}>Network</button>
					<button type="button" aria-pressed={s.source_type === 'simulator'} onclick={() => s && (s.source_type = 'simulator')}>Simulator</button>
				</div>
				{#if s.source_type === 'serial'}
					<div class="two">
						<label class="field"><span class="label">Port</span>
							<select class="inp mono" bind:value={s.serial_port}>
								<option value="">— choose —</option>
								{#each ports as p}<option>{p}</option>{/each}
								{#if s.serial_port && !ports.includes(s.serial_port)}<option>{s.serial_port}</option>{/if}
							</select>
						</label>
						<label class="field"><span class="label">Baud rate</span>
							<select class="inp mono" bind:value={s.baud_rate}>
								{#each [9600, 19200, 38400, 57600, 115200, 230400] as b}<option value={b}>{b}</option>{/each}
							</select>
						</label>
					</div>
					<div class="row"><button type="button" class="btn btn-ghost btn-sm" onclick={loadPorts}>Refresh ports</button><span class="fine">USB virtual COM ports usually ignore baud rate.</span></div>
				{:else if s.source_type === 'tcp'}
					<label class="field"><span class="label">Address</span><input class="inp mono" bind:value={s.tcp_address} placeholder="192.168.1.100:3601" /></label>
				{:else}
					<p class="fine">Simulates a USB box at the finish with a Store Mode loop at the top: a rider finishes every few seconds.</p>
				{/if}
				<label class="field"><span class="label">Mode</span>
					<select class="inp" bind:value={s.mode}>
						<option value="decoder">Decoder protocol: send commands, push passings, poll status</option>
						<option value="listen">Listen only: just read lines the device prints</option>
					</select>
				</label>
				<label class="check"><input type="checkbox" bind:checked={s.auto_start} /> Connect automatically when the app starts</label>
			</div>
		</section>

		<section class="panel span">
			<div class="ph"><span><b>Timing points & runs</b></span></div>
			<div class="pb grid">
				<p class="fine">Live reads at the box this laptop is plugged into get the <b>box point</b>. Passings created by a loop in Store Mode (the stored start, read out of the tag at the finish) are named by their loop ID. A run is a start passing followed by a finish passing of the same chip.</p>
				<div class="three">
					<label class="field"><span class="label">Box point (live reads)</span><input class="inp" bind:value={s.timing_point} /></label>
					<label class="field"><span class="label">Unmapped loop point</span><input class="inp" bind:value={s.loop_default} /></label>
					<label class="field"><span class="label">Ignore repeat reads within (s)</span><input class="inp mono" type="number" min="0" bind:value={s.dedupe_seconds} /></label>
				</div>
				<div>
					<span class="label">Loop IDs</span>
					<div class="loops">
						{#each s.loop_points as lp, i}
							<div class="loop">
								<input class="inp mono" type="number" min="1" max="8" bind:value={lp.loop_id} aria-label="Loop ID" />
								<input class="inp" bind:value={lp.name} aria-label="Point name" />
								<button type="button" class="btn btn-ghost btn-sm" onclick={() => s && s.loop_points.splice(i, 1)}>Remove</button>
							</div>
						{/each}
						<div><button type="button" class="btn btn-secondary btn-sm" onclick={() => s && s.loop_points.push({ loop_id: s.loop_points.length + 1, name: '' })}>Add loop</button></div>
					</div>
				</div>
				<div class="three">
					<label class="field"><span class="label">Run starts at</span><input class="inp" bind:value={s.start_point} /></label>
					<label class="field"><span class="label">Run ends at</span><input class="inp" bind:value={s.finish_point} /></label>
					<label class="field"><span class="label">Max run length (s)</span><input class="inp mono" type="number" min="1" bind:value={s.max_run_seconds} /></label>
				</div>
			</div>
		</section>

		<div class="span row">
			<button class="btn btn-primary" type="submit">Save</button>
			<button class="btn btn-secondary" type="button" onclick={(e) => save(e, true)}>Save & reconnect</button>
			{#if saved}<span class="fine">{saved}</span>{/if}
			{#if err}<span class="fine" style="color:var(--err)">{err}</span>{/if}
			<span class="spacer"></span>
			<button class="btn btn-danger" type="button" onclick={quit}>Quit app</button>
		</div>
	</form>
{/if}

<style>
	.cols { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; align-items: start; }
	.span { grid-column: 1 / -1; }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
	.three { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; }
	.loops { display: grid; gap: 6px; margin-top: 8px; max-width: 520px; }
	.loop { display: grid; grid-template-columns: 80px 1fr auto; gap: 6px; }
	@media (max-width: 900px) { .cols, .three { grid-template-columns: minmax(0, 1fr); } }
</style>
