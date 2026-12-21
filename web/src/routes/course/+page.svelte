<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type CoursePoint, type Settings } from '#lib/api.ts';
	import Icon from '#lib/Icon.svelte';

	let s = $state<Settings | null>(null);
	let course = $state<CoursePoint[]>([]);
	let saved = $state('');
	let err = $state('');

	onMount(async () => {
		s = await api.get<Settings>('/api/settings');
		course = s.course?.length
			? s.course.map((p) => ({ ...p }))
			: [
					{ name: s.start_point || 'Start', source: 'loop', loop_id: 1 },
					{ name: s.timing_point || 'Finish', source: 'box' }
				];
	});

	const role = (i: number) => (i === 0 ? 'Start' : i === course.length - 1 ? 'Finish' : `Split ${i}`);
	const total = $derived(course[course.length - 1]?.distance_m ?? 0);
	// Diagram positions: by distance when every point has one, else evenly spaced.
	const pos = $derived.by(() => {
		const all = course.every((p, i) => i === 0 || (p.distance_m ?? 0) > 0) && total > 0;
		return course.map((p, i) => (all ? ((i === 0 ? 0 : p.distance_m ?? 0) / total) * 100 : (i / Math.max(1, course.length - 1)) * 100));
	});

	function addSplit() {
		const used = new Set(course.filter((p) => p.source === 'loop').map((p) => p.loop_id));
		let id = 1;
		while (used.has(id)) id++;
		const n = course.length - 1;
		course.splice(n, 0, { name: `Split ${n}`, source: 'loop', loop_id: id });
	}

	function move(i: number, dir: number) {
		const j = i + dir;
		if (j < 0 || j >= course.length) return;
		[course[i], course[j]] = [course[j], course[i]];
	}

	async function save(e: Event) {
		e.preventDefault();
		if (!s) return;
		err = '';
		saved = '';
		try {
			s = await api.put<Settings>('/api/settings', { ...s, course });
			course = s.course.map((p) => ({ ...p }));
			saved = 'Course saved. New reads use it straight away; run times are recalculated for existing reads.';
		} catch (x) {
			err = (x as Error).message;
		}
	}
</script>

<div class="page">
	<div class="page-head">
		<div>
			<h1>Course</h1>
			<p>Lay out the timing points in the order riders pass them. The first point starts a run and the last one finishes it. Anything in between becomes a split.</p>
		</div>
	</div>

	{#if s}
		<section class="card diagram-card">
			<div class="diagram" aria-hidden="true">
				<div class="track"></div>
				{#each course as p, i}
					<div class={['node', i === 0 ? 'start' : i === course.length - 1 ? 'finish' : 'split']} style:left="{pos[i]}%">
						<span class="pin"></span>
						<span class="name">{p.name || role(i)}</span>
						<span class="meta">{p.source === 'loop' ? `Loop ${p.loop_id ?? '?'}` : p.box_id ? `Box ${p.box_id}` : 'Timing box'}{p.distance_m ? `, ${p.distance_m} m` : ''}</span>
					</div>
				{/each}
			</div>
		</section>

		<form class="stack" onsubmit={save}>
			<section class="card">
				<div class="card-head">
					<div><h2>Timing points</h2><p class="sub">Loops in Store Mode are read out of the chip at the timing box, so they don't need their own connection.</p></div>
					<button type="button" class="btn btn-default btn-sm" onclick={addSplit}><Icon name="plus" />Add split</button>
				</div>
				<div class="table-wrap">
					<table class="points">
						<thead><tr><th>Role</th><th>Name</th><th>Detected by</th><th>Loop ID or box</th><th>Distance from start</th><th></th></tr></thead>
						<tbody>
							{#each course as p, i}
								<tr>
									<td><span class={['badge', i === 0 || i === course.length - 1 ? 'brand' : '']}>{role(i)}</span></td>
									<td><input class="input" bind:value={p.name} aria-label="Name" /></td>
									<td>
										<select class="input" bind:value={p.source} aria-label="Detected by">
											<option value="loop">A loop</option>
											<option value="box">The timing box's own reads</option>
										</select>
									</td>
									<td>
										{#if p.source === 'loop'}
											<input class="input narrow" type="number" min="1" max="8" bind:value={p.loop_id} aria-label="Loop ID" />
										{:else}
											<input class="input" bind:value={p.box_id} placeholder="Any box" aria-label="Box ID" />
										{/if}
									</td>
									<td>
										{#if i === 0}<span class="faint">0 m</span>{:else}
											<div class="suffix"><input class="input" type="number" min="0" bind:value={p.distance_m} placeholder="Optional" aria-label="Distance" /><span>m</span></div>
										{/if}
									</td>
									<td class="actions">
										<button type="button" class="btn btn-quiet btn-sm" onclick={() => move(i, -1)} disabled={i === 0} aria-label="Move up"><Icon name="up" /></button>
										<button type="button" class="btn btn-quiet btn-sm" onclick={() => move(i, 1)} disabled={i === course.length - 1} aria-label="Move down"><Icon name="down" /></button>
										<button type="button" class="btn btn-quiet btn-sm" onclick={() => course.splice(i, 1)} disabled={course.length <= 2} aria-label="Remove"><Icon name="trash" /></button>
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
				<div class="card-foot hint">Set each loop box to its own loop ID. Distances are optional and only used to show speeds.</div>
			</section>

			<section class="card">
				<div class="card-head"><h2>Run limits</h2></div>
				<div class="card-body cols-3">
					<label class="field"><span>Shortest possible run</span><div class="suffix"><input class="input" type="number" min="0" bind:value={s.min_run_seconds} /><span>seconds</span></div><span class="hint">Faster pairings are treated as stray reads.</span></label>
					<label class="field"><span>Longest possible run</span><div class="suffix"><input class="input" type="number" min="1" bind:value={s.max_run_seconds} /><span>seconds</span></div><span class="hint">Starts older than this are dropped.</span></label>
					<label class="field"><span>Name for loops not on the course</span><input class="input" bind:value={s.loop_default} placeholder="Loop 4, Loop 5, …" /><span class="hint">Leave empty to name them by loop ID.</span></label>
				</div>
			</section>

			<div class="actions-bar">
				<button class="btn btn-primary" type="submit">Save course</button>
				{#if saved}<span class="small" style="color:var(--ok)">{saved}</span>{/if}
				{#if err}<span class="small" style="color:var(--bad)">{err}</span>{/if}
			</div>
		</form>
	{/if}
</div>

<style>
	.diagram-card { margin-bottom: 16px; padding: 28px 64px 22px; }
	.diagram { position: relative; height: 92px; }
	.track { position: absolute; left: 0; right: 0; top: 14px; height: 4px; border-radius: 2px; background: var(--line-strong); }
	.node { position: absolute; top: 0; transform: translateX(-50%); display: grid; justify-items: center; gap: 4px; text-align: center; width: 140px; }
	.pin { width: 32px; height: 32px; border-radius: 50%; background: var(--surface); border: 3px solid var(--ink-4); }
	.start .pin, .finish .pin { border-color: var(--brand); background: var(--brand); }
	.split .pin { width: 20px; height: 20px; margin-top: 6px; border-color: var(--brand); }
	.name { font-weight: 600; color: var(--ink); font-size: 13.5px; }
	.meta { font-size: 12px; color: var(--ink-3); }
	.points td { white-space: nowrap; vertical-align: middle; }
	.points .input { min-width: 140px; }
	.points .narrow { min-width: 0; width: 80px; }
	.suffix { display: flex; align-items: center; border: 1px solid var(--line-strong); border-radius: var(--r); background: var(--surface); overflow: hidden; max-width: 180px; }
	.suffix .input { border: 0; box-shadow: none; min-width: 0; }
	.suffix span { padding: 0 11px; color: var(--ink-3); font-size: 13px; white-space: nowrap; }
	.suffix:focus-within { border-color: var(--brand); box-shadow: 0 0 0 3px var(--brand-soft); }
	.actions-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
</style>
