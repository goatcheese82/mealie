<script lang="ts">
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import RowActions from '#lib/data/RowActions.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { buildFilter } from '#lib/planner/rule-filter.js';
	import type { Option } from '#lib/recipes/draft.js';
	import { readFilter, type ReadFilter } from '#lib/recipes/filter-names.js';
	import FilterFields from '#lib/recipes/FilterFields.svelte';
	import { moved } from '#lib/recipes/move.js';

	type Cookbook = components['schemas']['CookbookOut'];
	/** A cookbook with the names of what its filter has, when the form can read the filter. */
	type Row = ReadFilter & { book: Cookbook };

	let rows = $state<Row[]>([]);
	let loaded = $state(false);
	let error = $state('');
	const mine = $derived(rows.filter((r) => r.book.canEdit));
	const others = $derived(rows.filter((r) => !r.book.canEdit));

	// The form. `editing` is the id of the cookbook that it changes, or "new".
	let editing = $state('');
	let name = $state('');
	let description = $state('');
	let isPublic = $state(false);
	let tags = $state<Option[]>([]);
	let categories = $state<Option[]>([]);
	let tools = $state<Option[]>([]);
	let asText = $state(false);
	let filterText = $state('');
	let busy = $state(false);
	let formError = $state('');

	const ids = (list: Option[]) => list.map((o) => o.id);
	const names = (list: Option[]) => list.map((o) => o.name).join(', ');
	const row = async (book: Cookbook): Promise<Row> => ({
		book,
		...(await readFilter(book.filter))
	});

	async function show(books: Cookbook[]) {
		rows = await Promise.all(books.map(row));
		loaded = true;
	}

	async function load() {
		const result = await api.GET('/api/v1/cookbooks').catch(() => undefined);
		if (result?.data) await show(result.data.items);
		else error = problemMessage(result?.error, m.cookbooks_load_failed());
	}
	void load();

	function open(r?: Row) {
		editing = r?.book.id ?? 'new';
		name = r?.book.name ?? '';
		description = r?.book.description ?? '';
		isPublic = r?.book.public ?? false;
		tags = r?.parts?.tags ?? [];
		categories = r?.parts?.categories ?? [];
		tools = r?.parts?.tools ?? [];
		// A filter that the form cannot read stays text.
		asText = !!r && !r.parts && r.book.filter !== '';
		filterText = r?.book.filter ?? '';
		formError = '';
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (!name.trim()) {
			formError = m.cookbooks_error_name();
			return;
		}
		const old = rows.find((r) => r.book.id === editing)?.book;
		const body = {
			name: name.trim(),
			description: description.trim(),
			filter: asText
				? filterText.trim()
				: buildFilter({ tagIds: ids(tags), categoryIds: ids(categories), toolIds: ids(tools) }),
			public: isPublic
		};
		busy = true;
		formError = '';
		const result = await (
			old
				? api.PUT('/api/v1/cookbooks/{id}', { params: { path: { id: old.id } }, body })
				: api.POST('/api/v1/cookbooks', { body })
		).catch(() => undefined);
		busy = false;
		if (!result?.data) {
			formError = problemMessage(result?.error, m.error_generic());
			return;
		}
		editing = '';
		await load();
	}

	async function remove(book: Cookbook) {
		error = '';
		const result = await api
			.DELETE('/api/v1/cookbooks/{id}', { params: { path: { id: book.id } } })
			.catch(() => undefined);
		// 404: another person removed it.
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
		}
		if (editing === book.id) editing = '';
		await load();
	}

	async function move(index: number, by: number) {
		error = '';
		const next = moved(mine, index, by);
		if (next === mine) return;
		const result = await api
			.PUT('/api/v1/cookbooks/order', { body: { ids: next.map((r) => r.book.id) } })
			.catch(() => undefined);
		if (result?.data) await show(result.data.items);
		else {
			error = problemMessage(result?.error, m.error_generic());
			await load();
		}
	}
</script>

<svelte:head><title>{m.cookbooks_title()} · {m.app_name()}</title></svelte:head>

{#snippet form()}
	<!-- A change in the form takes an old error away. -->
	<form
		class="grid gap-4 rounded-lg border bg-muted/30 p-4"
		onsubmit={save}
		oninput={() => (formError = '')}
		novalidate
	>
		<Field label={m.cookbooks_name()} bind:value={name} maxlength={256} />
		<Textarea
			label={m.cookbooks_description()}
			bind:value={description}
			rows={2}
			maxlength={2000}
		/>
		<fieldset class="grid gap-4">
			<legend class="mb-1 text-sm font-medium">{m.cookbooks_recipes()}</legend>
			<p class="text-sm text-muted-foreground">{m.cookbooks_recipes_hint()}</p>
			<FilterFields bind:tags bind:categories bind:tools bind:asText bind:text={filterText} />
		</fieldset>
		<Checkbox label={m.cookbooks_public()} bind:checked={isPublic} />
		{#if formError}<Alert tone="error">{formError}</Alert>{/if}
		<div class="flex flex-wrap gap-2">
			<Button type="submit" disabled={busy}>{m.data_save()}</Button>
			<Button variant="outline" onclick={() => (editing = '')}>{m.cancel()}</Button>
		</div>
	</form>
{/snippet}

{#snippet about(r: Row)}
	{@const book = r.book}
	<p class="font-medium break-words">
		<a
			href="{resolve('/(app)/recipes')}?cookbook={encodeURIComponent(book.slug)}"
			class="text-primary underline-offset-4 hover:underline"
		>
			{book.name}
		</a>
		{#if book.public}
			<span class="ml-1 rounded-full bg-secondary px-2 py-0.5 text-xs font-normal">
				{m.cookbooks_public_badge()}
			</span>
		{/if}
	</p>
	{#if book.description}
		<p class="text-sm break-words whitespace-pre-line">{book.description}</p>
	{/if}
	{#if book.filter === ''}
		<p class="text-sm text-muted-foreground">{m.cookbooks_all_recipes()}</p>
	{:else if r.parts}
		<ul class="text-sm text-muted-foreground">
			{#if r.parts.tags.length > 0}
				<li>{m.planner_rule_summary_tags({ names: names(r.parts.tags) })}</li>
			{/if}
			{#if r.parts.categories.length > 0}
				<li>{m.planner_rule_summary_categories({ names: names(r.parts.categories) })}</li>
			{/if}
			{#if r.parts.tools.length > 0}
				<li>{m.planner_rule_summary_tools({ names: names(r.parts.tools) })}</li>
			{/if}
		</ul>
	{:else}
		<p class="font-mono text-xs [overflow-wrap:anywhere] text-muted-foreground">{book.filter}</p>
	{/if}
	{#if r.missing}
		<p class="text-sm text-destructive">{m.cookbooks_missing()}</p>
	{/if}
{/snippet}

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.cookbooks_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.cookbooks_intro()}</p>
</div>

<div>
	<Button onclick={() => open()} aria-expanded={editing === 'new'}>{m.cookbooks_add()}</Button>
</div>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if editing === 'new'}
	{@render form()}
{/if}

{#if loaded}
	<Card title={m.cookbooks_mine()}>
		{#if mine.length === 0}
			<p class="text-sm text-muted-foreground">{m.cookbooks_empty()}</p>
		{:else}
			<ul class="grid gap-3">
				{#each mine as r, i (r.book.id)}
					{@const book = r.book}
					<li class="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0">
						<div class="flex flex-wrap items-start gap-x-3 gap-y-2">
							<div class="min-w-0 flex-1 basis-56">{@render about(r)}</div>
							<div class="flex flex-wrap items-center gap-2">
								<Button
									variant="ghost"
									size="icon"
									disabled={i === 0}
									aria-label={m.recipe_move_up({ name: book.name })}
									onclick={() => move(i, -1)}
								>
									<ArrowUp class="size-4" aria-hidden="true" />
								</Button>
								<Button
									variant="ghost"
									size="icon"
									disabled={i === mine.length - 1}
									aria-label={m.recipe_move_down({ name: book.name })}
									onclick={() => move(i, 1)}
								>
									<ArrowDown class="size-4" aria-hidden="true" />
								</Button>
								<RowActions name={book.name} onedit={() => open(r)} ondelete={() => remove(book)} />
							</div>
						</div>
						{#if editing === book.id}
							{@render form()}
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</Card>

	{#if others.length > 0}
		<Card title={m.cookbooks_others()} description={m.cookbooks_others_hint()}>
			<ul class="grid gap-3">
				{#each others as r (r.book.id)}
					<li class="grid gap-1 border-b pb-3 last:border-b-0 last:pb-0">
						<p class="text-xs font-medium tracking-wide text-muted-foreground uppercase">
							{r.book.household.name}
						</p>
						{@render about(r)}
					</li>
				{/each}
			</ul>
		</Card>
	{/if}
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.cookbooks_loading()}</p>
{/if}
