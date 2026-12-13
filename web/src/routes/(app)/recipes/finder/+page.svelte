<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import MultiPicker from '#lib/components/ui/multi-picker.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { Option } from '#lib/recipes/draft.js';
	import {
		defaultChoices,
		FINDER_KEY,
		FINDER_LIMIT,
		finderQuery,
		MISSING_CHOICES,
		parseChoices,
		splitSuggestions,
		type Suggestion
	} from '#lib/recipes/finder.js';
	import { searchCategories, searchFoods, searchTags, searchTools } from '#lib/recipes/lookups.js';
	import RecipeCard from '#lib/recipes/RecipeCard.svelte';

	function stored(): string | null {
		// A browser can refuse storage. The page then starts from the defaults.
		try {
			return localStorage.getItem(FINDER_KEY);
		} catch {
			return null;
		}
	}

	let choices = $state(parseChoices(stored()));
	let items = $state<Suggestion[]>([]);
	let loading = $state(true);
	let failed = $state(false);
	let run = 0;

	const searchFoodOptions = async (q: string): Promise<Option[]> =>
		(await searchFoods(q)).map(({ id, name }) => ({ id, name }));

	const nothingChosen = $derived(choices.foods.length === 0 && choices.tools.length === 0);
	const parts = $derived(splitSuggestions(items));
	const sections = $derived(
		[
			{ title: m.finder_ready(), list: parts.ready },
			{ title: m.finder_almost(), list: parts.almost }
		].filter((s) => s.list.length > 0)
	);
	const names = (list: { name: string }[]) =>
		new Intl.ListFormat(getLocale(), { style: 'long', type: 'conjunction' }).format(
			list.map((x) => x.name)
		);

	// Searches at the start and after each change. A newer search wins over an older one.
	$effect(() => {
		const snapshot = $state.snapshot(choices);
		try {
			localStorage.setItem(FINDER_KEY, JSON.stringify(snapshot));
		} catch {
			// The search works without the stored choices.
		}
		const mine = ++run;
		loading = true;
		void api
			.GET('/api/v1/recipes/suggestions', { params: { query: finderQuery(snapshot) } })
			.then(({ data }) => data?.items)
			.catch(() => undefined)
			.then((found) => {
				if (mine !== run) return;
				loading = false;
				failed = !found;
				items = found ?? [];
			});
	});
</script>

<svelte:head><title>{m.finder_title()} · {m.app_name()}</title></svelte:head>

<div class="flex flex-wrap items-center gap-3">
	<div class="mr-auto">
		<h1 class="text-3xl font-semibold tracking-tight">{m.finder_title()}</h1>
		<p class="mt-1 text-sm text-muted-foreground">{m.finder_intro()}</p>
	</div>
	<a href={resolve('/(app)/recipes')} class={buttonVariants({ variant: 'outline' })}>
		{m.finder_all_recipes()}
	</a>
</div>

<Card title={m.finder_have()}>
	<div class="grid gap-x-6 gap-y-4 sm:grid-cols-2">
		<div class="grid content-start gap-3">
			<MultiPicker
				label={m.finder_foods()}
				bind:values={choices.foods}
				search={searchFoodOptions}
			/>
			<Checkbox label={m.finder_foods_on_hand()} bind:checked={choices.foodsOnHand} />
			<Checkbox label={m.finder_substitutions()} bind:checked={choices.substitutions} />
			<Select
				label={m.finder_max_missing_foods()}
				bind:value={
					() => String(choices.maxMissingFoods), (v) => (choices.maxMissingFoods = Number(v))
				}
			>
				{#each MISSING_CHOICES as count (count)}
					<option value={String(count)}>
						{count === 0 ? m.finder_missing_none() : m.finder_missing_up_to({ count })}
					</option>
				{/each}
			</Select>
		</div>
		<div class="grid content-start gap-3">
			<div>
				<MultiPicker label={m.finder_tools()} bind:values={choices.tools} search={searchTools} />
				<p class="mt-1.5 text-sm text-muted-foreground">{m.finder_tools_hint()}</p>
			</div>
			<Checkbox label={m.finder_tools_on_hand()} bind:checked={choices.toolsOnHand} />
			<Select
				label={m.finder_max_missing_tools()}
				bind:value={
					() => String(choices.maxMissingTools), (v) => (choices.maxMissingTools = Number(v))
				}
			>
				{#each MISSING_CHOICES as count (count)}
					<option value={String(count)}>
						{count === 0 ? m.finder_missing_none() : m.finder_missing_up_to({ count })}
					</option>
				{/each}
			</Select>
		</div>
		<MultiPicker label={m.data_tags()} bind:values={choices.tags} search={searchTags} />
		<MultiPicker
			label={m.data_categories()}
			bind:values={choices.categories}
			search={searchCategories}
		/>
	</div>
	<Button variant="outline" size="sm" class="mt-4" onclick={() => (choices = defaultChoices())}>
		{m.finder_clear()}
	</Button>
</Card>

<!-- The count tells a screen reader that the list changed. -->
<p class="sr-only" role="status">
	{loading ? m.finder_searching() : m.data_recipe_count({ count: items.length })}
</p>

{#if failed}
	<Alert tone="error">{m.error_generic()}</Alert>
{:else if items.length === 0}
	{#if !loading}
		<p class="text-muted-foreground">
			{nothingChosen ? m.finder_start() : m.finder_no_results()}
		</p>
	{/if}
{:else}
	{#if nothingChosen}
		<p class="text-sm text-muted-foreground">{m.finder_from_on_hand()}</p>
	{/if}
	{#each sections as section (section.title)}
		<section class="grid gap-3" aria-busy={loading}>
			<h2 class="text-xl font-semibold">
				{section.title}
				<span class="text-sm font-normal text-muted-foreground">
					· {m.data_recipe_count({ count: section.list.length })}
				</span>
			</h2>
			<ul class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
				{#each section.list as s (s.recipe.id)}
					<li>
						<RecipeCard recipe={s.recipe} heading="h3">
							<div class="grid gap-1 text-sm">
								{#if s.missingFoods.length > 0}
									<p>{m.finder_missing_foods({ list: names(s.missingFoods) })}</p>
								{/if}
								{#each s.substitutedFoods as swap (swap.food.id)}
									<p>
										{m.finder_swap({ substitute: swap.substitute.name, food: swap.food.name })}
									</p>
								{/each}
								{#if s.missingTools.length > 0}
									<p>{m.finder_missing_tools({ list: names(s.missingTools) })}</p>
								{/if}
							</div>
						</RecipeCard>
					</li>
				{/each}
			</ul>
		</section>
	{/each}
	{#if items.length >= FINDER_LIMIT}
		<p class="text-sm text-muted-foreground">{m.finder_limit({ count: items.length })}</p>
	{/if}
{/if}
