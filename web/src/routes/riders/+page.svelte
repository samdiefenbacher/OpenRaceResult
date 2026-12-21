<script lang="ts">
	import { onMount } from 'svelte';
	import { api, who, type Participant } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import Icon from '#lib/Icon.svelte';

	let people = $state<Participant[]>([]);
	let q = $state('');
	let err = $state('');
	let note = $state('');
	const blank = (): Participant => ({ id: 0, bib: '', first_name: '', last_name: '', category: '', transponder: '' });
	let form = $state<Participant>(blank());
	let fileInput = $state<HTMLInputElement>();

	async function load() {
		people = await api.get<Participant[]>('/api/participants');
	}
	onMount(load);

	$effect(() => {
		if (live.assigned) {
			const p = live.assigned.participant;
			note = `Chip ${live.assigned.transponder} assigned to ${who(p) || 'bib ' + p.bib}.`;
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
	const armedPerson = $derived(people.find((p) => p.id === live.armed));

	async function save(e: Event) {
		e.preventDefault();
		err = '';
		try {
			if (form.id) await api.put(`/api/participants/${form.id}`, form);
			else await api.post('/api/participants', form);
			note = form.id ? 'Rider updated.' : 'Rider added.';
			form = blank();
			await load();
		} catch (x) {
			err = (x as Error).message;
		}
	}

	async function remove(p: Participant) {
		await api.del(`/api/participants/${p.id}`);
		if (form.id === p.id) form = blank();
		await load();
	}

	async function importCSV(e: Event) {
		const f = (e.target as HTMLInputElement).files?.[0];
		if (!f) return;
		err = '';
		try {
			const r = await api.upload<{ imported: number }>('/api/participants/import', await f.text());
			note = `Imported ${r.imported} riders from ${f.name}.`;
			await load();
		} catch (x) {
			err = (x as Error).message;
		} finally {
			if (fileInput) fileInput.value = '';
		}
	}
</script>

<div class="page">
	<div class="page-head">
		<div>
			<h1>Riders</h1>
			<p>{people.length} riders, {withChip} with a chip assigned. To assign a chip, choose <b>Scan chip</b> and hold the tag near the timing box.</p>
		</div>
		<div class="row">
			<input bind:this={fileInput} type="file" accept=".csv,text/csv" onchange={importCSV} hidden />
			<button class="btn btn-default" onclick={() => fileInput?.click()}><Icon name="upload" />Import CSV</button>
		</div>
	</div>

	{#if live.armed}
		<div class="notice scanning">
			<span class="pulse"></span>
			<span class="grow">Hold a chip near the timing box to assign it to <b>{armedPerson ? who(armedPerson) || 'bib ' + armedPerson.bib : 'this rider'}</b>.</span>
			<button class="btn btn-default btn-sm" onclick={() => api.del('/api/assign')}>Cancel</button>
		</div>
	{/if}
	{#if live.assignError}<div class="notice bad gap">{live.assignError}</div>{/if}
	{#if err}<div class="notice bad gap">{err}</div>{/if}
	{#if note && !err}<div class="notice gap"><span class="grow">{note}</span><button class="btn btn-quiet btn-sm" onclick={() => (note = '')}>Dismiss</button></div>{/if}

	<div class="split">
		<section class="card">
			<div class="card-head">
				<div class="search">
					<Icon name="search" />
					<input class="input" placeholder="Search by name, bib or chip" bind:value={q} />
				</div>
			</div>
			<div class="table-wrap">
				<table>
					<thead><tr><th>Bib</th><th>Name</th><th>Category</th><th>Chip</th><th></th></tr></thead>
					<tbody>
						{#each filtered as p (p.id)}
							<tr>
								<td class="strong">{p.bib}</td>
								<td>{who(p)}</td>
								<td class="muted">{p.category}</td>
								<td>{#if p.transponder}<span class="mono">{p.transponder}</span>{:else}<span class="badge warn">No chip</span>{/if}</td>
								<td class="actions">
									<button class="btn btn-sm {live.armed === p.id ? 'btn-primary' : 'btn-default'}" onclick={() => api.post('/api/assign', { participant_id: p.id })}><Icon name="tag" />Scan chip</button>
									<button class="btn btn-quiet btn-sm" onclick={() => (form = { ...p })}>Edit</button>
									<button class="btn btn-quiet btn-sm" onclick={() => remove(p)}>Remove</button>
								</td>
							</tr>
						{:else}
							<tr><td colspan="5" class="empty">
								{#if people.length}<b>No matches</b>Try a different name, bib or chip code.{:else}<b>No riders yet</b>Add riders one at a time, or import a CSV with columns bib, first_name, last_name, category, transponder.{/if}
							</td></tr>
						{/each}
					</tbody>
				</table>
			</div>
		</section>

		<section class="card">
			<div class="card-head"><h2>{form.id ? 'Edit rider' : 'Add a rider'}</h2>{#if form.id}<button class="btn btn-quiet btn-sm" onclick={() => (form = blank())}>Cancel</button>{/if}</div>
			<form class="card-body stack" onsubmit={save}>
				<div class="cols-2">
					<label class="field"><span>Bib</span><input class="input" bind:value={form.bib} /></label>
					<label class="field"><span>Category</span><input class="input" bind:value={form.category} placeholder="Open" /></label>
				</div>
				<label class="field"><span>First name</span><input class="input" bind:value={form.first_name} /></label>
				<label class="field"><span>Last name</span><input class="input" bind:value={form.last_name} /></label>
				<label class="field"><span>Chip code</span><input class="input mono" bind:value={form.transponder} placeholder="Optional" /><span class="hint">Leave empty and use Scan chip to read it from the tag.</span></label>
				<button class="btn btn-primary" type="submit">{form.id ? 'Save rider' : 'Add rider'}</button>
			</form>
		</section>
	</div>
</div>

<style>
	.split { display: grid; grid-template-columns: minmax(0, 1fr) 320px; gap: 16px; align-items: start; }
	.search { position: relative; flex: 1; max-width: 360px; color: var(--ink-3); }
	.search :global(svg) { position: absolute; left: 11px; top: 50%; transform: translateY(-50%); }
	.search .input { padding-left: 34px; height: 34px; }
	.gap { margin-bottom: 16px; }
	.scanning { margin-bottom: 16px; }
	.pulse { width: 10px; height: 10px; border-radius: 50%; background: var(--brand); animation: pulse 1.4s ease-in-out infinite; flex: none; }
	@keyframes pulse { 50% { opacity: 0.25; } }
	@media (max-width: 1080px) { .split { grid-template-columns: minmax(0, 1fr); } }
</style>
