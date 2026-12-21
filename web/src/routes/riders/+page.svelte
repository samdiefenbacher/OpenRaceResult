<script lang="ts">
	import { onMount } from 'svelte';
	import { api, who, type Participant } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';

	let people = $state<Participant[]>([]);
	let q = $state('');
	let err = $state('');
	let note = $state('');
	let editing = $state<Participant | null>(null);
	const blank = (): Participant => ({ id: 0, bib: '', first_name: '', last_name: '', category: '', transponder: '' });
	let draft = $state<Participant>(blank());

	async function load() {
		people = await api.get<Participant[]>('/api/participants');
	}
	onMount(load);

	// Reload when the box assigns a chip.
	$effect(() => {
		if (live.assigned) {
			note = `Assigned ${live.assigned.transponder} to ${who(live.assigned.participant) || 'bib ' + live.assigned.participant.bib}`;
			load();
		}
	});

	const filtered = $derived(
		people.filter((p) => {
			const s = q.trim().toLowerCase();
			return !s || [p.bib, p.first_name, p.last_name, p.category, p.transponder].some((v) => v.toLowerCase().includes(s));
		})
	);
	const withChip = $derived(people.filter((p) => p.transponder).length);

	async function save(e: Event) {
		e.preventDefault();
		err = '';
		const p = editing ?? draft;
		try {
			if (p.id) await api.put(`/api/participants/${p.id}`, p);
			else await api.post('/api/participants', p);
			editing = null;
			draft = blank();
			await load();
		} catch (x) {
			err = (x as Error).message;
		}
	}

	async function remove(p: Participant) {
		await api.del(`/api/participants/${p.id}`);
		await load();
	}

	async function arm(p: Participant) {
		err = '';
		note = '';
		await api.post('/api/assign', { participant_id: p.id });
	}
	async function disarm() {
		await api.del('/api/assign');
	}

	let fileInput = $state<HTMLInputElement>();
	async function importCSV(e: Event) {
		const f = (e.target as HTMLInputElement).files?.[0];
		if (!f) return;
		err = '';
		try {
			const r = await api.upload<{ imported: number }>('/api/participants/import', await f.text());
			note = `Imported ${r.imported} riders`;
			await load();
		} catch (x) {
			err = (x as Error).message;
		} finally {
			if (fileInput) fileInput.value = '';
		}
	}

	const armedPerson = $derived(people.find((p) => p.id === live.armed));
</script>

<div class="rail"><span class="idx">03</span><span>Riders</span><span class="meta">{people.length} riders · {withChip} with chips</span></div>

<header class="page-head">
	<h1>Riders & <em>chips</em></h1>
	<p>Link each transponder to a rider. Import a CSV, type the chip code, or press <b>Tap chip</b> and hold the tag at the USB box. The next read is assigned and is not counted as a passing.</p>
</header>

{#if live.armed}
	<div class="armed">
		<span class="dot on"></span>
		<span>Waiting for a chip read at the box for <b>{armedPerson ? who(armedPerson) || 'bib ' + armedPerson.bib : 'rider #' + live.armed}</b><span class="caret"></span></span>
		<button class="btn btn-secondary btn-sm" onclick={disarm}>Cancel</button>
	</div>
{/if}
{#if live.assignError}<div class="alert err" style="margin-bottom:12px">{live.assignError}</div>{/if}
{#if err}<div class="alert err" style="margin-bottom:12px">{err}</div>{/if}
{#if note}<div class="alert" style="margin-bottom:12px">{note}</div>{/if}

<div class="layout">
	<section class="panel">
		<div class="ph">
			<span><b>Start list</b></span>
			<span class="end">
				<input class="inp search" placeholder="Search bib, name, chip" bind:value={q} />
			</span>
		</div>
		<div class="tbl-wrap">
			<table>
				<thead><tr><th>Bib</th><th>Name</th><th>Category</th><th>Transponder</th><th></th></tr></thead>
				<tbody>
					{#each filtered as p (p.id)}
						<tr>
							<td class="mono strong">{p.bib}</td>
							<td>{who(p)}</td>
							<td class="muted">{p.category}</td>
							<td class="mono">{#if p.transponder}{p.transponder}{:else}<span class="fine">none</span>{/if}</td>
							<td class="acts">
								<button class="btn btn-sm {live.armed === p.id ? 'btn-accent' : 'btn-secondary'}" onclick={() => arm(p)}>Tap chip</button>
								<button class="btn btn-ghost btn-sm" onclick={() => (editing = { ...p })}>Edit</button>
								<button class="btn btn-ghost btn-sm" onclick={() => remove(p)}>Delete</button>
							</td>
						</tr>
					{:else}
						<tr><td colspan="5" class="empty">No riders yet. Add one or import a CSV.</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>

	<aside class="grid side">
		<section class="panel">
			<div class="ph"><span>{editing ? 'Edit rider' : 'Add rider'}</span>{#if editing}<button class="btn btn-ghost btn-sm" onclick={() => (editing = null)}>Cancel</button>{/if}</div>
			{#if editing}
				<form class="pb grid" onsubmit={save}>
					<div class="two">
						<label class="field"><span class="label">Bib</span><input class="inp mono" bind:value={editing.bib} /></label>
						<label class="field"><span class="label">Category</span><input class="inp" bind:value={editing.category} /></label>
					</div>
					<label class="field"><span class="label">First name</span><input class="inp" bind:value={editing.first_name} /></label>
					<label class="field"><span class="label">Last name</span><input class="inp" bind:value={editing.last_name} /></label>
					<label class="field"><span class="label">Transponder</span><input class="inp mono" bind:value={editing.transponder} placeholder="e.g. KCBKM93" /></label>
					<button class="btn btn-primary" type="submit">Save rider</button>
				</form>
			{:else}
				<form class="pb grid" onsubmit={save}>
					<div class="two">
						<label class="field"><span class="label">Bib</span><input class="inp mono" bind:value={draft.bib} /></label>
						<label class="field"><span class="label">Category</span><input class="inp" bind:value={draft.category} placeholder="Open, Junior…" /></label>
					</div>
					<label class="field"><span class="label">First name</span><input class="inp" bind:value={draft.first_name} /></label>
					<label class="field"><span class="label">Last name</span><input class="inp" bind:value={draft.last_name} /></label>
					<label class="field"><span class="label">Transponder</span><input class="inp mono" bind:value={draft.transponder} placeholder="optional, or use Tap chip" /></label>
					<button class="btn btn-primary" type="submit">Add rider</button>
				</form>
			{/if}
		</section>

		<section class="panel">
			<div class="ph"><span>Import CSV</span></div>
			<div class="pb grid">
				<p class="fine">Header row required. Columns: bib, first_name, last_name (or name), category, transponder. Existing bibs are updated.</p>
				<input bind:this={fileInput} type="file" accept=".csv,text/csv" onchange={importCSV} hidden />
				<button class="btn btn-secondary" onclick={() => fileInput?.click()}>Choose CSV file</button>
			</div>
		</section>
	</aside>
</div>

<style>
	.layout { display: grid; grid-template-columns: minmax(0, 1fr) 320px; gap: 16px; align-items: start; }
	.side { gap: 16px; }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
	.search { height: 24px; width: 220px; font-size: 12px; text-transform: none; letter-spacing: 0; }
	.acts { text-align: right; }
	.acts .btn + .btn { margin-left: 4px; }
	.armed { display: flex; align-items: center; gap: 12px; padding: 12px 14px; margin-bottom: 12px; border: 1px solid var(--accent); background: var(--accent-wash); color: var(--tx); }
	.armed > span:nth-child(2) { flex: 1; }
	@media (max-width: 1000px) { .layout { grid-template-columns: minmax(0, 1fr); } }
</style>
