<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import DataList from '#lib/data/DataList.svelte';
	import MergeForm from '#lib/data/MergeForm.svelte';
	import { PagedList } from '#lib/data/paged-list.svelte.js';
	import { canOrganize } from '#lib/data/permissions.js';
	import RowActions from '#lib/data/RowActions.svelte';
	import SeedCard from '#lib/data/SeedCard.svelte';
	import UnitForm from '#lib/data/UnitForm.svelte';
	import { blankUnit, unitBody, unitDraft, type Unit, type UnitDraft } from '#lib/data/units.js';
	import { m } from '#lib/paraglide/messages.js';
	import { searchUnits } from '#lib/recipes/lookups.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const editable = $derived(canOrganize(data.user));

	const list = new PagedList<Unit>(
		async (q, cursor) =>
			(await api.GET('/api/v1/units', { params: { query: { q: q || undefined, cursor } } })).data
	);
	let draft = $state(blankUnit());
	let editing = $state<{ id: string; draft: UnitDraft } | null>(null);
	// The id of the unit whose merge form is open.
	let merging = $state('');
	let error = $state('');

	$effect(() => {
		void list.reload();
	});

	async function create() {
		const { response, error: err } = await api.POST('/api/v1/units', { body: unitBody(draft) });
		error = response.ok ? '' : problemMessage(err, m.error_generic());
		if (!response.ok) return;
		draft = blankUnit();
		await list.reload();
	}

	async function save() {
		if (!editing) return;
		const { response, error: err } = await api.PUT('/api/v1/units/{id}', {
			params: { path: { id: editing.id } },
			body: unitBody(editing.draft)
		});
		error = response.ok ? '' : problemMessage(err, m.error_generic());
		if (!response.ok) return;
		editing = null;
		await list.reload();
	}

	async function remove(id: string) {
		await api.DELETE('/api/v1/units/{id}', { params: { path: { id } } });
		await list.reload();
	}

	async function merge(id: string, intoId: string) {
		const { response, error: err } = await api.POST('/api/v1/units/{id}/merge', {
			params: { path: { id } },
			body: { intoId }
		});
		error = response.ok ? '' : problemMessage(err, m.error_generic());
		if (!response.ok) return;
		merging = '';
		await list.reload();
	}

	async function seed(locale: string) {
		const { data: res } = await api.POST('/api/v1/seeds/units', { body: { locale } });
		if (!res) return undefined;
		await list.reload();
		return m.seed_units_done({ count: res.units });
	}
</script>

<svelte:head><title>{m.data_units()} · {m.app_name()}</title></svelte:head>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if editable}
	<SeedCard title={m.seed_units_title()} description={m.seed_description()} {seed} />
	<Card title={m.data_add_unit()}>
		<UnitForm bind:draft submitLabel={m.data_add()} onsubmit={create} />
	</Card>
{/if}

<Card title={m.data_units()}>
	<DataList {list}>
		{#snippet row(item: Unit)}
			{#if editing?.id === item.id}
				<UnitForm
					bind:draft={editing.draft}
					submitLabel={m.data_save()}
					onsubmit={save}
					oncancel={() => (editing = null)}
				/>
			{:else if merging === item.id}
				<MergeForm
					name={item.name}
					explanation={m.merge_unit_explain({ name: item.name })}
					search={async (q: string) => (await searchUnits(q)).filter((u) => u.id !== item.id)}
					onmerge={(into: { id: string }) => merge(item.id, into.id)}
					oncancel={() => (merging = '')}
				/>
			{:else}
				<div class="flex flex-wrap items-center gap-3">
					<div class="min-w-0 flex-1 basis-full sm:basis-0">
						<span class="font-medium">{item.name}</span>
						{#if item.abbreviation}
							<span class="text-sm text-muted-foreground">({item.abbreviation})</span>
						{/if}
						{#if item.pluralName}
							<span class="text-sm text-muted-foreground">· {item.pluralName}</span>
						{/if}
					</div>
					{#if editable}
						<RowActions
							name={item.name}
							onedit={() => (editing = { id: item.id, draft: unitDraft(item) })}
							onmerge={() => (merging = item.id)}
							ondelete={() => remove(item.id)}
						/>
					{/if}
				</div>
			{/if}
		{/snippet}
	</DataList>
</Card>
