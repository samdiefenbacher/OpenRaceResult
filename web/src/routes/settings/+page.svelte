<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Settings } from '#lib/api.ts';
	import Icon from '#lib/Icon.svelte';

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
			saved = reconnect ? 'Settings saved. Reconnecting to the timing box.' : 'Settings saved.';
		} catch (x) {
			err = (x as Error).message;
		}
	}

	async function quit() {
		await api.post('/api/shutdown');
		saved = 'OpenRaceResult has stopped. You can close this tab.';
	}
</script>

<div class="page narrow">
	<div class="page-head">
		<div><h1>Settings</h1><p>Saved on this computer.</p></div>
	</div>

	{#if s}
		<form class="stack" onsubmit={(e) => save(e)}>
			<section class="card">
				<div class="card-head"><h2>Event</h2></div>
				<div class="card-body stack">
					<label class="field"><span>Event name</span><input class="input" bind:value={s.event_name} /></label>
					<div class="cols-2">
						<label class="field"><span>Race day</span><input class="input" type="date" bind:value={s.event_date} /><span class="hint">Boxes without GPS report time of day only; passings are placed on this date.</span></label>
						<label class="field"><span>Time zone</span><input class="input" bind:value={s.timezone} placeholder="This computer's time zone" /><span class="hint">For example America/New_York.</span></label>
					</div>
				</div>
			</section>

			<section class="card">
				<div class="card-head"><h2>Timing box connection</h2></div>
				<div class="card-body stack">
					<div class="segmented" role="group" aria-label="Connection type">
						<button type="button" aria-pressed={s.source_type === 'serial'} onclick={() => s && (s.source_type = 'serial')}>USB cable</button>
						<button type="button" aria-pressed={s.source_type === 'tcp'} onclick={() => s && (s.source_type = 'tcp')}>Network</button>
						<button type="button" aria-pressed={s.source_type === 'simulator'} onclick={() => s && (s.source_type = 'simulator')}>Simulator</button>
					</div>
					{#if s.source_type === 'serial'}
						<div class="cols-2">
							<label class="field"><span>Port</span>
								<select class="input" bind:value={s.serial_port}>
									<option value="">Choose a port</option>
									{#each ports as p}<option>{p}</option>{/each}
									{#if s.serial_port && !ports.includes(s.serial_port)}<option>{s.serial_port}</option>{/if}
								</select>
							</label>
							<label class="field"><span>Speed (baud)</span>
								<select class="input" bind:value={s.baud_rate}>
									{#each [9600, 19200, 38400, 57600, 115200, 230400] as b}<option value={b}>{b}</option>{/each}
								</select>
							</label>
						</div>
						<div class="row"><button type="button" class="btn btn-quiet btn-sm" onclick={loadPorts}>Refresh port list</button><span class="hint">Not sure which port? Use Search on the Timing box page.</span></div>
					{:else if s.source_type === 'tcp'}
						<label class="field"><span>Box address</span><input class="input mono" bind:value={s.tcp_address} placeholder="192.168.1.100:3601" /></label>
					{:else}
						<p class="hint">The simulator acts like a USB box at the finish with a loop at the start. A rider finishes every few seconds, so you can try every screen without hardware.</p>
					{/if}
					<label class="field"><span>How to talk to the box</span>
						<select class="input" bind:value={s.mode}>
							<option value="decoder">Standard: request passings and status from the box</option>
							<option value="listen">Listen only: read whatever the box sends</option>
						</select>
					</label>
					<label class="check"><input type="checkbox" bind:checked={s.auto_start} /> Connect when OpenRaceResult starts</label>
				</div>
			</section>

			<section class="card">
				<div class="card-head"><div><h2>Timing points and runs</h2><p class="sub">How passings are named and paired into run times.</p></div></div>
				<div class="card-body stack">
					<div class="cols-2">
						<label class="field"><span>Reads at this timing box</span><input class="input" bind:value={s.timing_point} /><span class="hint">The box plugged into this computer, usually the finish.</span></label>
						<label class="field"><span>Ignore repeat reads within</span>
							<div class="suffix"><input class="input" type="number" min="0" bind:value={s.dedupe_seconds} /><span>seconds</span></div>
							<span class="hint">0 keeps every read.</span>
						</label>
					</div>
					<div class="field">
						<span>Loops</span>
						<span class="hint">Times recorded by a loop (for example at the top of the hill) are named by the loop ID set on the loop box.</span>
						<div class="loops">
							{#each s.loop_points as lp, i}
								<div class="loop">
									<label class="suffix pre"><span>ID</span><input class="input" type="number" min="1" max="8" bind:value={lp.loop_id} aria-label="Loop ID" /></label>
									<input class="input" bind:value={lp.name} placeholder="Start" aria-label="Timing point name" />
									<button type="button" class="btn btn-quiet btn-sm" onclick={() => s && s.loop_points.splice(i, 1)}>Remove</button>
								</div>
							{/each}
							<div><button type="button" class="btn btn-default btn-sm" onclick={() => s && s.loop_points.push({ loop_id: s.loop_points.length + 1, name: '' })}><Icon name="plus" />Add loop</button></div>
						</div>
					</div>
					<label class="field"><span>Name for other loops</span><input class="input" bind:value={s.loop_default} /></label>
					<div class="cols-2">
						<label class="field"><span>Runs start at</span><input class="input" bind:value={s.start_point} /></label>
						<label class="field"><span>Runs end at</span><input class="input" bind:value={s.finish_point} /></label>
						<label class="field"><span>Shortest possible run</span><div class="suffix"><input class="input" type="number" min="0" bind:value={s.min_run_seconds} /><span>seconds</span></div><span class="hint">Faster pairings are treated as stray reads.</span></label>
						<label class="field"><span>Longest possible run</span><div class="suffix"><input class="input" type="number" min="1" bind:value={s.max_run_seconds} /><span>seconds</span></div><span class="hint">Starts older than this are dropped.</span></label>
					</div>
				</div>
			</section>

			<div class="actions-bar">
				<button class="btn btn-primary" type="submit">Save settings</button>
				<button class="btn btn-default" type="button" onclick={(e) => save(e, true)}>Save and reconnect</button>
				{#if saved}<span class="small" style="color:var(--ok)">{saved}</span>{/if}
				{#if err}<span class="small" style="color:var(--bad)">{err}</span>{/if}
				<span class="grow"></span>
				<button class="btn btn-danger" type="button" onclick={quit}>Quit OpenRaceResult</button>
			</div>
		</form>
	{/if}
</div>

<style>
	.narrow { max-width: 860px; }
	.loops { display: grid; gap: 8px; margin-top: 4px; }
	.loop { display: grid; grid-template-columns: 110px minmax(0, 1fr) auto; gap: 8px; align-items: center; }
	.suffix { display: flex; align-items: center; border: 1px solid var(--line-strong); border-radius: var(--r); background: var(--surface); overflow: hidden; }
	.suffix .input { border: 0; box-shadow: none; }
	.suffix span { padding: 0 11px; color: var(--ink-3); font-size: 13px; white-space: nowrap; }
	.suffix:focus-within { border-color: var(--brand); box-shadow: 0 0 0 3px var(--brand-soft); }
	.actions-bar { position: sticky; bottom: 0; display: flex; flex-wrap: wrap; align-items: center; gap: 10px; padding: 14px 0; background: var(--canvas); border-top: 1px solid var(--line); }
</style>
