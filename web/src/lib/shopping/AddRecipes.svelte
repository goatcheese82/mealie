<script lang="ts">
	import { untrack } from 'svelte';
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import {
		active,
		batchCount,
		choices,
		chosenCount,
		chunks,
		lineText,
		MAX_RECIPES,
		recipeBodies,
		type RecipeBatches,
		type RecipeChoice,
		type RecipeLines
	} from './recipes.js';

	type Props = {
		/** The recipes to add, with their batches. */
		recipes: RecipeBatches[];
		/** The name for a new list. */
		listName: string;
		/** How many plan entries have no recipe, for a note. */
		without?: number;
		onclose: () => void;
	};
	let { recipes, listName, without = 0, onclose }: Props = $props();
	const titleId = $props.id();

	const NEW = 'new';
	// The form is for the recipes that the page had when it opened.
	const wanted = untrack(() => recipes);

	let lists = $state<{ id: string; name: string }[]>([]);
	let listId = $state(NEW);
	let newName = $state(untrack(() => listName));
	let rows = $state<RecipeChoice[]>([]);
	// The recipes that show their lines. A person opens and closes them.
	let opened = $state<Record<string, boolean>>({});
	let loading = $state(true);
	let saving = $state(false);
	let error = $state('');
	// The list that has the recipes now.
	let done = $state<{ id: string; name: string; count: number; first: string } | undefined>();

	async function load() {
		const [listed, ...parts] = await Promise.all([
			api.GET('/api/v1/shopping-lists').catch(() => undefined),
			...chunks(
				wanted.map((r) => r.recipeId),
				MAX_RECIPES
			).map((recipeIds) =>
				api
					.GET('/api/v1/shopping-lists/recipe-lines', { params: { query: { recipeIds } } })
					.catch(() => undefined)
			)
		]);
		loading = false;
		const bad = [listed, ...parts].find((r) => !r?.data);
		if (!listed?.data || parts.some((p) => !p?.data)) {
			error = problemMessage(bad?.error, m.shopping_to_list_load_failed());
			return;
		}
		lists = listed.data.items;
		if (lists.length > 0) listId = lists[0].id;
		const found: RecipeLines[] = parts.flatMap((p) => p?.data?.items ?? []);
		rows = choices(found, wanted);
		// One recipe has room for its lines. A week does not.
		if (rows.length === 1) opened = { [rows[0].recipe.id]: true };
	}
	void load();

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (saving) return;
		error = '';
		const chosen = active(rows);
		const badBatches = chosen.find((c) => batchCount(c.batches) === undefined);
		if (chosen.length === 0) error = m.shopping_to_list_error_none();
		else if (badBatches) error = m.shopping_to_list_error_batches({ name: badBatches.recipe.name });
		else if (listId === NEW && !newName.trim()) error = m.shopping_error_name();
		if (error) return;

		saving = true;
		let target = lists.find((l) => l.id === listId);
		if (!target) {
			const made = await api
				.POST('/api/v1/shopping-lists', { body: { name: newName.trim() } })
				.catch(() => undefined);
			if (!made?.data) {
				error = problemMessage(made?.error, m.error_generic());
				saving = false;
				return;
			}
			// A second try must not make a second list.
			target = { id: made.data.id, name: made.data.name };
			lists = [target, ...lists];
			listId = target.id;
		}
		for (const body of recipeBodies(rows)) {
			const result = await api
				.POST('/api/v1/shopping-lists/{id}/recipes', { params: { path: { id: target.id } }, body })
				.catch(() => undefined);
			if (!result?.data) {
				error = problemMessage(result?.error, m.error_generic());
				saving = false;
				return;
			}
		}
		saving = false;
		done = { ...target, count: chosen.length, first: chosen[0].recipe.name };
	}
</script>

<section
	class="grid gap-4 rounded-xl border bg-card p-4 text-card-foreground shadow-sm sm:p-5"
	aria-labelledby={titleId}
>
	<h2 id={titleId} class="text-lg font-semibold">{m.shopping_to_list_title()}</h2>
	{#if done}
		<Alert tone="success">
			{done.count === 1
				? m.shopping_to_list_done_one({ name: done.first, list: done.name })
				: m.shopping_to_list_done({ count: done.count, list: done.name })}
		</Alert>
		<div class="flex flex-wrap gap-2">
			<a href={resolve('/(app)/shopping/[id]', { id: done.id })} class={buttonVariants()}>
				{m.shopping_to_list_open()}
			</a>
			<Button variant="outline" onclick={onclose}>{m.close()}</Button>
		</div>
	{:else if loading}
		<p class="text-sm text-muted-foreground" role="status">{m.shopping_to_list_loading()}</p>
	{:else if rows.length === 0}
		{#if error}
			<Alert tone="error">{error}</Alert>
		{:else}
			<p class="text-sm text-muted-foreground">{m.shopping_to_list_no_recipes()}</p>
		{/if}
		<div><Button variant="outline" onclick={onclose}>{m.close()}</Button></div>
	{:else}
		<!-- A change of the form takes an old problem away. -->
		<form class="grid gap-4" onsubmit={submit} oninput={() => (error = '')} novalidate>
			<div class="grid gap-3 sm:grid-cols-2">
				<Select label={m.shopping_to_list_list()} bind:value={listId}>
					{#each lists as l (l.id)}
						<option value={l.id}>{l.name}</option>
					{/each}
					<option value={NEW}>{m.shopping_to_list_new()}</option>
				</Select>
				{#if listId === NEW}
					<Field label={m.shopping_to_list_new_name()} bind:value={newName} maxlength={256} />
				{/if}
			</div>

			<ul class="grid gap-3">
				{#each rows as row (row.recipe.id)}
					{@const scale = batchCount(row.batches) ?? 1}
					<li class="grid gap-2 rounded-lg border p-3">
						<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
							<label class="mr-auto flex min-w-0 items-center gap-2 font-medium">
								<input
									type="checkbox"
									class="size-4 shrink-0 accent-primary"
									bind:checked={row.on}
									disabled={row.lines.length === 0}
								/>
								<span class="break-words">{row.recipe.name}</span>
							</label>
							{#if row.lines.length > 0}
								<label class="flex items-center gap-2 text-sm">
									<span aria-hidden="true">{m.shopping_to_list_batches()}</span>
									<input
										aria-label={m.shopping_to_list_batches_of({ name: row.recipe.name })}
										bind:value={row.batches}
										inputmode="decimal"
										maxlength={8}
										disabled={!row.on}
										class="h-9 w-20 rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
									/>
								</label>
							{/if}
						</div>
						{#if row.lines.length === 0}
							<p class="text-sm text-muted-foreground">{m.shopping_to_list_no_lines()}</p>
						{:else if row.on}
							<details bind:open={opened[row.recipe.id]}>
								<summary class="cursor-pointer text-sm text-muted-foreground">
									{m.shopping_to_list_lines({
										chosen: chosenCount(row),
										total: row.lines.length
									})}
								</summary>
								<ul class="mt-2 grid gap-1.5">
									{#each row.lines as line (line.id)}
										<li>
											<label class="flex items-start gap-2 text-sm">
												<input
													type="checkbox"
													class="mt-0.5 size-4 shrink-0 accent-primary"
													bind:checked={row.chosen[line.id]}
												/>
												<span class="break-words">
													{lineText(line, scale)}
													{#if line.recipe}
														<span class="text-muted-foreground">
															{m.shopping_to_list_line_recipe()}
														</span>
													{/if}
													{#if line.onHand}
														<span class="text-muted-foreground">
															{m.shopping_to_list_on_hand()}
														</span>
													{/if}
												</span>
											</label>
										</li>
									{/each}
								</ul>
							</details>
						{/if}
					</li>
				{/each}
			</ul>

			<p class="text-xs text-muted-foreground">
				{m.shopping_to_list_hint()}
				{#if without === 1}
					{m.shopping_to_list_without_one()}
				{:else if without > 1}
					{m.shopping_to_list_without({ count: without })}
				{/if}
			</p>
			{#if error}<Alert tone="error">{error}</Alert>{/if}
			<div class="flex flex-wrap gap-2">
				<Button type="submit" disabled={saving}>{m.shopping_to_list_submit()}</Button>
				<Button variant="outline" onclick={onclose}>{m.cancel()}</Button>
			</div>
		</form>
	{/if}
</section>
