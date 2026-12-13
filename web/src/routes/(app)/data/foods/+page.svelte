<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import DataList from '#lib/data/DataList.svelte';
	import FoodForm from '#lib/data/FoodForm.svelte';
	import {
		blankFood,
		foodBody,
		foodDraft,
		type Food,
		type FoodDraft,
		type Label
	} from '#lib/data/foods.js';
	import MergeForm from '#lib/data/MergeForm.svelte';
	import { PagedList } from '#lib/data/paged-list.svelte.js';
	import { canOrganize } from '#lib/data/permissions.js';
	import RowActions from '#lib/data/RowActions.svelte';
	import SeedCard from '#lib/data/SeedCard.svelte';
	import { substitutionList } from '#lib/data/substitutions.js';
	import { m } from '#lib/paraglide/messages.js';
	import { searchFoods } from '#lib/recipes/lookups.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const editable = $derived(canOrganize(data.user));

	let labels = $state<Label[]>([]);
	const labelById = $derived(new Map(labels.map((l) => [l.id, l])));
	let labelFilter = $state('');

	const list = new PagedList<Food>(
		async (q, cursor) =>
			(
				await api.GET('/api/v1/foods', {
					params: { query: { q: q || undefined, cursor, labelId: labelFilter || undefined } }
				})
			).data
	);
	let draft = $state(blankFood());
	let editing = $state<{ id: string; extras: Food['extras'] } | null>(null);
	// The edit form's fields. They are apart from editing, so that the form
	// never reads them through a value that is null.
	let editDraft = $state<FoodDraft>(blankFood());
	// The id of the food whose merge form is open.
	let merging = $state('');
	let error = $state('');

	async function loadLabels() {
		const { data: page } = await api.GET('/api/v1/labels', { params: { query: { limit: 200 } } });
		labels = page?.items ?? [];
	}

	$effect(() => {
		void loadLabels();
	});

	// Reloads at the start and whenever the label filter changes.
	$effect(() => {
		void labelFilter;
		void list.reload();
	});

	async function create() {
		const { response, error: err } = await api.POST('/api/v1/foods', { body: foodBody(draft) });
		error = response.ok ? '' : problemMessage(err, m.error_generic());
		if (!response.ok) return;
		draft = blankFood();
		await list.reload();
	}

	async function save() {
		if (!editing) return;
		const { response, error: err } = await api.PUT('/api/v1/foods/{id}', {
			params: { path: { id: editing.id } },
			body: foodBody(editDraft, editing.extras)
		});
		error = response.ok ? '' : problemMessage(err, m.error_generic());
		if (!response.ok) return;
		editing = null;
		await list.reload();
	}

	async function remove(id: string) {
		await api.DELETE('/api/v1/foods/{id}', { params: { path: { id } } });
		await list.reload();
	}

	async function merge(id: string, intoId: string) {
		const { response, error: err } = await api.POST('/api/v1/foods/{id}/merge', {
			params: { path: { id } },
			body: { intoId }
		});
		error = response.ok ? '' : problemMessage(err, m.error_generic());
		if (!response.ok) return;
		merging = '';
		await list.reload();
	}

	async function toggleOnHand(item: Food, onHand: boolean) {
		const { response } = await api.PUT('/api/v1/foods/{id}/on-hand', {
			params: { path: { id: item.id } },
			body: { onHand }
		});
		if (response.ok) item.onHand = onHand;
		else error = m.error_generic();
	}

	async function seed(locale: string) {
		const { data: res } = await api.POST('/api/v1/seeds/foods', { body: { locale } });
		if (!res) return undefined;
		await Promise.all([loadLabels(), list.reload()]);
		return m.seed_foods_done({ foods: res.foods, labels: res.labels });
	}
</script>

<svelte:head><title>{m.data_foods()} · {m.app_name()}</title></svelte:head>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if editable}
	<SeedCard title={m.seed_foods_title()} description={m.seed_description()} {seed} />
	<Card title={m.data_add_food()}>
		<FoodForm bind:draft {labels} submitLabel={m.data_add()} onsubmit={create} />
	</Card>
{/if}

<Card title={m.data_foods()}>
	<DataList {list}>
		{#snippet filters()}
			<Select label={m.data_label()} bind:value={labelFilter} class="min-w-40">
				<option value="">{m.data_all_labels()}</option>
				{#each labels as l (l.id)}
					<option value={l.id}>{l.name}</option>
				{/each}
			</Select>
		{/snippet}
		{#snippet row(item: Food)}
			{#if editing?.id === item.id}
				<FoodForm
					bind:draft={editDraft}
					{labels}
					foodId={item.id}
					submitLabel={m.data_save()}
					onsubmit={save}
					oncancel={() => (editing = null)}
				/>
			{:else if merging === item.id}
				<MergeForm
					name={item.name}
					explanation={m.merge_food_explain({ name: item.name })}
					search={async (q: string) => (await searchFoods(q)).filter((f) => f.id !== item.id)}
					onmerge={(into: { id: string }) => merge(item.id, into.id)}
					oncancel={() => (merging = '')}
				/>
			{:else}
				{@const label = item.labelId ? labelById.get(item.labelId) : undefined}
				<div class="flex flex-wrap items-center gap-3">
					<div class="min-w-0 flex-1 basis-full sm:basis-0">
						<span class="font-medium">{item.name}</span>
						{#if item.pluralName}
							<span class="text-sm text-muted-foreground">· {item.pluralName}</span>
						{/if}
						{#if item.substitutions.length > 0}
							<span class="block text-sm text-muted-foreground">
								{m.substitution_list({ list: substitutionList(item.substitutions) })}
							</span>
						{/if}
					</div>
					{#if label}
						<span class="flex items-center gap-1.5 text-sm text-muted-foreground">
							<span
								class="size-3 rounded-full border"
								style:background-color={label.color}
								aria-hidden="true"
							></span>
							{label.name}
						</span>
					{/if}
					<label class="flex items-center gap-2 text-sm">
						<input
							type="checkbox"
							class="size-4 accent-primary"
							checked={item.onHand}
							onchange={(e) => toggleOnHand(item, e.currentTarget.checked)}
						/>
						{m.data_on_hand()}
					</label>
					{#if editable}
						<RowActions
							name={item.name}
							onedit={() => {
								editDraft = foodDraft(item);
								editing = { id: item.id, extras: item.extras };
							}}
							onmerge={() => (merging = item.id)}
							ondelete={() => remove(item.id)}
						/>
					{/if}
				</div>
			{/if}
		{/snippet}
	</DataList>
</Card>
