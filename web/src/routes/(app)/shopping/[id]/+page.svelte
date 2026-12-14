<script lang="ts">
	import Minus from '@lucide/svelte/icons/minus';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Plus from '@lucide/svelte/icons/plus';
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import Trash from '@lucide/svelte/icons/trash-2';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Picker from '#lib/components/ui/picker.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { Option } from '#lib/recipes/draft.js';
	import { searchRecipes } from '#lib/recipes/lookups.js';
	import { moved } from '#lib/recipes/move.js';
	import ItemForm from '#lib/shopping/ItemForm.svelte';
	import {
		activeRecipes,
		batchText,
		checkedItems,
		itemText,
		listText,
		movedIds,
		openGroups,
		parsedItem,
		recipeNames,
		type ItemBody,
		type ItemGroup,
		type ShoppingItem,
		type ShoppingList
	} from '#lib/shopping/items.js';

	/** How often the page asks for the list again, for changes of other people. */
	const REFRESH_MS = 5000;

	const id = $derived(page.params.id ?? '');
	const path = $derived({ path: { id } });

	let list = $state<ShoppingList | null>(null);
	let missing = $state(false);
	let error = $state('');

	const groups = $derived(list ? openGroups(list) : []);
	const checked = $derived(list ? checkedItems(list) : []);
	const recipes = $derived(list ? activeRecipes(list) : []);

	type Answer = { data?: ShoppingList; error?: unknown; response: Response } | undefined;

	/** Takes a list from the server, unless the page has a newer one. */
	function take(next: ShoppingList) {
		if (next.id !== id) return;
		if (list && list.id === next.id && Date.parse(next.updatedAt) < Date.parse(list.updatedAt)) {
			return;
		}
		list = next;
	}

	async function load() {
		const want = id;
		const result = await api
			.GET('/api/v1/shopping-lists/{id}', { params: { path: { id: want } } })
			.catch(() => undefined);
		if (want !== id) return;
		if (result?.response.status === 404) {
			missing = true;
			list = null;
		} else if (result?.data) {
			take(result.data);
		} else if (!list) {
			error = problemMessage(result?.error, m.shopping_load_failed());
		}
	}

	$effect(() => {
		// A new id: start again.
		void id;
		list = null;
		missing = false;
		error = '';
		editing = '';
		void load();
	});

	// Other people of the household change the list too.
	$effect(() => {
		const refresh = () => {
			if (document.visibilityState === 'visible' && !missing) void load();
		};
		const timer = setInterval(refresh, REFRESH_MS);
		document.addEventListener('visibilitychange', refresh);
		return () => {
			clearInterval(timer);
			document.removeEventListener('visibilitychange', refresh);
		};
	});

	/**
	 * Runs a request that changes the list and answers with the list. The
	 * answer is a problem to show, or nothing.
	 */
	async function change(request: () => Promise<Answer>): Promise<string | undefined> {
		error = '';
		const result = await request().catch(() => undefined);
		if (result?.data) {
			take(result.data);
			return undefined;
		}
		if (result?.response.status === 404) {
			// Another person removed the item or the list.
			await load();
			return undefined;
		}
		return problemMessage(result?.error, m.error_generic());
	}

	/** As change, and shows a problem at the top of the page. */
	async function run(request: () => Promise<Answer>) {
		const problem = await change(request);
		if (problem) {
			error = problem;
			await load();
		}
	}

	// A new item.
	let line = $state('');
	let adding = $state(false);
	let lineInput = $state<HTMLInputElement | null>(null);

	async function addLine(e: SubmitEvent) {
		e.preventDefault();
		const text = line.trim();
		if (text === '' || adding) return;
		adding = true;
		// The server reads the line into an amount, a unit and a food. When
		// it cannot, the line is the note of the item.
		const read = await api
			.POST('/api/v1/ingredients/parse', { body: { lines: [text], reader: 'rules' } })
			.catch(() => undefined);
		const parsed = read?.data?.items[0];
		const item: ItemBody = parsed ? parsedItem(parsed) : { note: text };
		const problem = await change(() =>
			api.POST('/api/v1/shopping-lists/{id}/items', { params: path, body: { items: [item] } })
		);
		adding = false;
		if (problem) error = problem;
		else line = '';
		lineInput?.focus();
	}

	// The item with an open form.
	let editing = $state('');

	function setChecked(item: ShoppingItem, value: boolean) {
		// The page shows the check at once, and the answer of the server then has the last word.
		if (list) {
			list = {
				...list,
				items: list.items.map((i) => (i.id === item.id ? { ...i, checked: value } : i))
			};
		}
		if (editing === item.id) editing = '';
		void run(() =>
			api.PUT('/api/v1/shopping-lists/{id}/checked', {
				params: path,
				body: { checked: value, itemIds: [item.id] }
			})
		);
	}

	const setAll = (value: boolean) =>
		run(() =>
			api.PUT('/api/v1/shopping-lists/{id}/checked', { params: path, body: { checked: value } })
		);

	async function save(item: ShoppingItem, body: ItemBody & { checked: boolean }) {
		const problem = await change(() =>
			api.PUT('/api/v1/shopping-lists/{id}/items/{itemId}', {
				params: { path: { id, itemId: item.id } },
				body
			})
		);
		if (!problem) editing = '';
		return problem;
	}

	function remove(item: ShoppingItem) {
		editing = '';
		void run(() =>
			api.DELETE('/api/v1/shopping-lists/{id}/items/{itemId}', {
				params: { path: { id, itemId: item.id } }
			})
		);
	}

	function move(group: ItemGroup, index: number, by: number) {
		const itemIds = movedIds(group.items, index, by);
		if (!itemIds) return;
		void run(() =>
			api.PUT('/api/v1/shopping-lists/{id}/order', { params: path, body: { itemIds } })
		);
	}

	let confirmingChecked = $state(false);

	async function removeChecked() {
		confirmingChecked = false;
		await run(() => api.DELETE('/api/v1/shopping-lists/{id}/checked-items', { params: path }));
	}

	// Recipes.
	let recipe = $state<Option | null>(null);
	let batches = $state('1');
	let recipeError = $state('');
	let addingRecipe = $state(false);
	const findRecipes = searchRecipes();

	const addBatches = (recipeId: string, scale: number) =>
		change(() =>
			api.POST('/api/v1/shopping-lists/{id}/recipes', {
				params: path,
				body: { recipes: [{ recipeId, scale }] }
			})
		);

	async function addRecipe(e: SubmitEvent) {
		e.preventDefault();
		if (addingRecipe) return;
		const scale = Number(batches);
		if (!recipe) recipeError = m.shopping_recipe_error();
		else if (!(scale > 0)) recipeError = m.planner_error_scale();
		else recipeError = '';
		if (!recipe || recipeError) return;
		addingRecipe = true;
		recipeError = (await addBatches(recipe.id, scale)) ?? '';
		addingRecipe = false;
		if (!recipeError) {
			recipe = null;
			batches = '1';
		}
	}

	const oneMore = (recipeId: string) =>
		run(() =>
			api.POST('/api/v1/shopping-lists/{id}/recipes', {
				params: path,
				body: { recipes: [{ recipeId, scale: 1 }] }
			})
		);

	const takeOff = (recipeId: string, count?: number) =>
		run(() =>
			api.DELETE('/api/v1/shopping-lists/{id}/recipes/{recipeId}', {
				params: { path: { id, recipeId }, query: { batches: count } }
			})
		);

	// The order of the labels.
	let ordering = $state(false);

	const orderLabels = (labelIds: string[]) =>
		run(() =>
			api.PUT('/api/v1/shopping-lists/{id}/label-order', { params: path, body: { labelIds } })
		);

	function moveLabel(index: number, by: number) {
		if (!list) return;
		const next = moved(list.labels, index, by);
		if (next !== list.labels) void orderLabels(next.map((l) => l.id));
	}

	// Copy.
	let copied = $state<'yes' | 'no' | ''>('');

	async function copy() {
		if (!list) return;
		try {
			await navigator.clipboard.writeText(listText(list, m.shopping_no_label()));
			copied = 'yes';
		} catch {
			copied = 'no';
		}
	}
</script>

<svelte:head>
	<title>{list?.name ?? m.shopping_title()} · {m.app_name()}</title>
</svelte:head>

{#snippet row(item: ShoppingItem, group: ItemGroup | undefined, index: number)}
	{@const text = itemText(item)}
	{@const names = list ? recipeNames(item, list) : []}
	<li class="grid gap-2 border-b py-1 last:border-b-0">
		<div class="flex items-start gap-2">
			<label class="flex min-w-0 flex-1 cursor-pointer items-start gap-3 py-2">
				<input
					type="checkbox"
					class="mt-0.5 size-5 shrink-0 accent-primary"
					checked={item.checked}
					onchange={(e) => setChecked(item, e.currentTarget.checked)}
				/>
				<span class="min-w-0">
					<span
						class={item.checked ? 'break-words text-muted-foreground line-through' : 'break-words'}
					>
						{text}
					</span>
					{#if names.length > 0}
						<span class="block text-xs text-muted-foreground">
							{m.shopping_from_recipes({ names: names.join(', ') })}
						</span>
					{/if}
				</span>
			</label>
			{#if group}
				<Button
					variant="ghost"
					size="icon"
					aria-label={m.data_edit_named({ name: text })}
					aria-expanded={editing === item.id}
					onclick={() => (editing = editing === item.id ? '' : item.id)}
				>
					<Pencil class="size-4" aria-hidden="true" />
				</Button>
			{:else}
				<Button
					variant="ghost"
					size="icon"
					aria-label={m.data_delete_named({ name: text })}
					onclick={() => remove(item)}
				>
					<Trash class="size-4" aria-hidden="true" />
				</Button>
			{/if}
		</div>
		{#if group && editing === item.id && list}
			<ItemForm
				{item}
				labels={list.labels}
				canUp={index > 0}
				canDown={index < group.items.length - 1}
				onsave={(body: ItemBody & { checked: boolean }) => save(item, body)}
				onmove={(by: number) => move(group, index, by)}
				onremove={() => remove(item)}
				oncancel={() => (editing = '')}
			/>
		{/if}
	</li>
{/snippet}

<p>
	<a
		href={resolve('/(app)/shopping')}
		class="text-sm text-primary underline-offset-4 hover:underline"
	>
		{m.shopping_back()}
	</a>
</p>

{#if missing}
	<Alert tone="error">{m.shopping_not_found()}</Alert>
{:else if !list}
	{#if error}
		<Alert tone="error">{error}</Alert>
	{:else}
		<p class="text-sm text-muted-foreground" role="status">{m.shopping_loading()}</p>
	{/if}
{:else}
	<div class="flex flex-wrap items-end gap-x-6 gap-y-3">
		<h1 class="min-w-0 text-3xl font-semibold tracking-tight break-words">{list.name}</h1>
		<div class="ml-auto flex flex-wrap gap-2">
			<Button variant="outline" onclick={copy}>{m.shopping_copy()}</Button>
			<Button variant="outline" aria-expanded={ordering} onclick={() => (ordering = !ordering)}>
				{m.shopping_labels_title()}
			</Button>
		</div>
	</div>
	{#if copied}
		<Alert tone={copied === 'yes' ? 'success' : 'error'}>
			{copied === 'yes' ? m.shopping_copied() : m.shopping_copy_failed()}
		</Alert>
	{/if}

	{#if ordering}
		<Card title={m.shopping_labels_title()} description={m.shopping_labels_hint()}>
			{#if list.labels.length === 0}
				<p class="text-sm text-muted-foreground">{m.shopping_labels_none()}</p>
			{:else}
				<ol class="grid gap-1">
					{#each list.labels as label, i (label.id)}
						<li class="flex items-center gap-2">
							<span
								class="size-3 shrink-0 rounded-full border"
								style:background-color={label.color}
								aria-hidden="true"
							></span>
							<span class="min-w-0 flex-1 break-words">{label.name}</span>
							<Button
								variant="ghost"
								size="icon"
								disabled={i === 0}
								aria-label={m.recipe_move_up({ name: label.name })}
								onclick={() => moveLabel(i, -1)}
							>
								<ArrowUp class="size-4" aria-hidden="true" />
							</Button>
							<Button
								variant="ghost"
								size="icon"
								disabled={i === list.labels.length - 1}
								aria-label={m.recipe_move_down({ name: label.name })}
								onclick={() => moveLabel(i, 1)}
							>
								<ArrowDown class="size-4" aria-hidden="true" />
							</Button>
						</li>
					{/each}
				</ol>
				<div class="mt-3">
					<Button variant="outline" size="sm" onclick={() => orderLabels([])}>
						{m.shopping_labels_reset()}
					</Button>
				</div>
			{/if}
		</Card>
	{/if}

	<form class="grid gap-1.5" onsubmit={addLine} novalidate>
		<label for="shopping-line" class="text-sm font-medium">{m.shopping_add_label()}</label>
		<div class="flex gap-2">
			<input
				id="shopping-line"
				bind:this={lineInput}
				bind:value={line}
				maxlength={1000}
				autocomplete="off"
				enterkeyhint="done"
				placeholder={m.shopping_add_placeholder()}
				aria-describedby="shopping-line-hint"
				class="h-10 w-full min-w-0 flex-1 rounded-md border border-input bg-transparent px-3 py-1 shadow-xs outline-none placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring"
			/>
			<Button type="submit" class="h-10" disabled={adding}>{m.shopping_add_button()}</Button>
		</div>
		<p id="shopping-line-hint" class="text-xs text-muted-foreground">{m.shopping_add_hint()}</p>
	</form>

	{#if error}<Alert tone="error">{error}</Alert>{/if}

	{#if groups.length === 0}
		<p class="text-sm text-muted-foreground">
			{list.items.length === 0 ? m.shopping_list_empty() : m.shopping_all_checked()}
		</p>
	{:else}
		{#each groups as group (group.label?.id ?? '')}
			<section class="rounded-xl border bg-card px-4 py-3 text-card-foreground shadow-sm sm:px-5">
				<h2 class="flex items-center gap-2 text-sm font-semibold tracking-wide uppercase">
					{#if group.label}
						<span
							class="size-3 shrink-0 rounded-full border"
							style:background-color={group.label.color}
							aria-hidden="true"
						></span>
					{/if}
					{group.label?.name ?? m.shopping_no_label()}
				</h2>
				<ul>
					{#each group.items as item, i (item.id)}
						{@render row(item, group, i)}
					{/each}
				</ul>
			</section>
		{/each}
	{/if}

	{#if list.items.length > 0}
		<div class="flex flex-wrap gap-2">
			{#if groups.length > 0}
				<Button variant="outline" size="sm" onclick={() => setAll(true)}>
					{m.shopping_check_all()}
				</Button>
			{/if}
			{#if checked.length > 0}
				<Button variant="outline" size="sm" onclick={() => setAll(false)}>
					{m.shopping_uncheck_all()}
				</Button>
				{#if confirmingChecked}
					<span class="self-center text-sm">
						{m.shopping_remove_checked_confirm({ count: checked.length })}
					</span>
					<Button variant="destructive" size="sm" onclick={removeChecked}>
						{m.data_delete()}
					</Button>
					<Button variant="outline" size="sm" onclick={() => (confirmingChecked = false)}>
						{m.cancel()}
					</Button>
				{:else}
					<Button variant="outline" size="sm" onclick={() => (confirmingChecked = true)}>
						{m.shopping_remove_checked()}
					</Button>
				{/if}
			{/if}
		</div>
	{/if}

	{#if checked.length > 0}
		<details class="rounded-xl border bg-card px-4 py-3 text-card-foreground shadow-sm sm:px-5">
			<summary class="cursor-pointer text-sm font-semibold">
				{m.shopping_checked_title({ count: checked.length })}
			</summary>
			<ul class="mt-1">
				{#each checked as item (item.id)}
					{@render row(item, undefined, 0)}
				{/each}
			</ul>
		</details>
	{/if}

	<Card title={m.shopping_recipes_title()}>
		{#if recipes.length === 0}
			<p class="text-sm text-muted-foreground">{m.shopping_recipes_none()}</p>
		{:else}
			<ul class="grid gap-2">
				{#each recipes as r (r.recipe.id)}
					{@const name = r.recipe.name}
					<li class="flex flex-wrap items-center gap-x-3 gap-y-1 border-b pb-2 last:border-b-0">
						<div class="min-w-0 flex-1 basis-48">
							<a
								href={resolve('/(app)/recipe/[slug]', { slug: r.recipe.slug })}
								class="font-medium break-words text-primary underline-offset-4 hover:underline"
							>
								{name}
							</a>
							<p class="text-sm text-muted-foreground">
								{r.scale === 1
									? m.shopping_recipe_batch_one()
									: m.shopping_recipe_batches({ count: batchText(r.scale) })}
							</p>
						</div>
						<div class="flex flex-wrap items-center gap-1">
							<Button
								variant="ghost"
								size="icon"
								aria-label={m.shopping_recipe_less({ name })}
								onclick={() => takeOff(r.recipe.id, 1)}
							>
								<Minus class="size-4" aria-hidden="true" />
							</Button>
							<Button
								variant="ghost"
								size="icon"
								aria-label={m.shopping_recipe_more({ name })}
								onclick={() => oneMore(r.recipe.id)}
							>
								<Plus class="size-4" aria-hidden="true" />
							</Button>
							<Button
								variant="outline"
								size="sm"
								aria-label={m.shopping_recipe_remove({ name })}
								onclick={() => takeOff(r.recipe.id)}
							>
								{m.data_delete()}
							</Button>
						</div>
					</li>
				{/each}
			</ul>
		{/if}

		<form class="mt-4 grid gap-3 rounded-lg border bg-muted/30 p-3" onsubmit={addRecipe} novalidate>
			<h3 class="text-sm font-semibold">{m.shopping_recipe_add_title()}</h3>
			<div class="grid gap-3 sm:grid-cols-[1fr_8rem]">
				<Picker
					label={m.planner_recipe()}
					bind:value={recipe}
					search={findRecipes}
					placeholder={m.planner_recipe_placeholder()}
				/>
				<Field
					label={m.planner_scale()}
					type="number"
					min="0.25"
					step="0.25"
					inputmode="decimal"
					bind:value={batches}
				/>
			</div>
			<p class="text-xs text-muted-foreground">{m.shopping_recipe_add_hint()}</p>
			{#if recipeError}<Alert tone="error">{recipeError}</Alert>{/if}
			<div>
				<Button type="submit" disabled={addingRecipe}>{m.shopping_recipe_add_button()}</Button>
			</div>
		</form>
	</Card>
{/if}
