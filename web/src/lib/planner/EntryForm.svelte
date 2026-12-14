<script lang="ts">
	import { untrack } from 'svelte';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Picker from '#lib/components/ui/picker.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { Option } from '#lib/recipes/draft.js';
	import { searchRecipes } from '#lib/recipes/lookups.js';
	import { ENTRY_TYPES, type EntryType, type PlanEntry } from './entries.js';
	import { typeLabel } from './labels.js';
	import { isDay, weekStart } from './week.js';

	type Props = {
		/** The entry to change. Leave it out to add an entry. */
		entry?: PlanEntry;
		/** The list that a new entry goes to: a day, or the week that starts on the day. */
		day: string;
		wholeWeek: boolean;
		/** The first day of the week of the household: 0 for Sunday. */
		firstDay: number;
		onsaved: () => void | Promise<void>;
		oncancel: () => void;
	};
	let { entry, day, wholeWeek, firstDay, onsaved, oncancel }: Props = $props();

	// The form starts with the entry and then has its own state: a new load of
	// the plan must not remove text that the person did not save yet.
	const first = untrack(() => ({ entry, day, wholeWeek }));
	let type = $state<string>(first.entry?.entryType ?? 'dinner');
	let recipe = $state<Option | null>(
		first.entry?.recipe ? { id: first.entry.recipe.id, name: first.entry.recipe.name } : null
	);
	let title = $state(first.entry?.title ?? '');
	let note = $state(first.entry?.note ?? '');
	let scale = $state(String(first.entry?.recipeScale ?? 1));
	let dayText = $state(first.entry?.day ?? first.day);
	let anyDay = $state(first.entry?.wholeWeek ?? first.wholeWeek);

	let busy = $state(false);
	let error = $state('');
	const findRecipes = searchRecipes();

	// A problem goes away when the person changes what the problem is about.
	$effect(() => {
		void [recipe, title, dayText, scale, type];
		error = '';
	});

	/** The day for the server: a week entry is on the first day of its week. */
	function listDay(): string {
		return anyDay ? weekStart(dayText, firstDay) : dayText;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		const batches = Number(scale);
		if (!recipe && title.trim() === '') error = m.planner_error_content();
		else if (!isDay(dayText)) error = m.planner_error_day();
		else if (recipe && !(batches > 0)) error = m.planner_error_scale();
		else error = '';
		if (error) return;
		const body = {
			day: listDay(),
			wholeWeek: anyDay,
			entryType: type as EntryType,
			title: title.trim(),
			note: note.trim(),
			recipeId: recipe?.id,
			recipeScale: recipe ? batches : 1
		};
		busy = true;
		const result = await (
			entry
				? api.PUT('/api/v1/meal-plan/entries/{id}', { params: { path: { id: entry.id } }, body })
				: api.POST('/api/v1/meal-plan/entries', { body })
		).catch(() => undefined);
		busy = false;
		if (!result?.data) {
			error = problemMessage(result?.error, m.error_generic());
			return;
		}
		await onsaved();
	}

	async function random() {
		if (busy) return;
		busy = true;
		error = '';
		const result = await api
			.POST('/api/v1/meal-plan/entries/random', {
				body: { day: listDay(), wholeWeek: anyDay, entryType: type as EntryType }
			})
			.catch(() => undefined);
		busy = false;
		if (!result?.data) {
			error = problemMessage(result?.error, m.error_generic());
			return;
		}
		await onsaved();
	}
</script>

<form class="grid gap-3 rounded-lg border bg-muted/30 p-3" onsubmit={save} novalidate>
	<div class="grid gap-3 sm:grid-cols-2">
		<Select label={m.planner_meal()} bind:value={type}>
			{#each ENTRY_TYPES as t (t)}
				<option value={t}>{typeLabel[t]()}</option>
			{/each}
		</Select>
		{#if entry}
			<Field label={m.planner_day()} type="date" bind:value={dayText} required />
		{/if}
	</div>
	{#if entry}
		<Checkbox label={m.planner_whole_week()} bind:checked={anyDay} />
	{/if}
	<Picker
		label={m.planner_recipe()}
		bind:value={recipe}
		search={findRecipes}
		placeholder={m.planner_recipe_placeholder()}
	/>
	{#if recipe}
		<Field
			label={m.planner_scale()}
			hint={m.planner_scale_hint()}
			type="number"
			min="0.25"
			step="0.25"
			inputmode="decimal"
			bind:value={scale}
			class="max-w-40"
		/>
	{/if}
	<Field
		label={m.planner_entry_title()}
		hint={m.planner_entry_title_hint()}
		bind:value={title}
		maxlength={256}
	/>
	<Textarea label={m.planner_note()} bind:value={note} rows={2} maxlength={2000} />

	{#if error}<Alert tone="error">{error}</Alert>{/if}

	<div class="flex flex-wrap items-center gap-2">
		<Button type="submit" disabled={busy}>{m.data_save()}</Button>
		<Button variant="outline" onclick={oncancel}>{m.cancel()}</Button>
		{#if !entry}
			<Button variant="outline" onclick={random} disabled={busy}>{m.planner_random()}</Button>
		{/if}
	</div>
	{#if !entry}
		<p class="text-xs text-muted-foreground">{m.planner_random_hint()}</p>
	{/if}
</form>
