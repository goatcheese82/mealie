<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { Option } from '#lib/recipes/draft.js';
	import { FINDER_KEY, finderQuery, type FinderChoices } from '#lib/recipes/finder.js';
	import { searchCategories, searchFoods, searchTags, searchTools } from '#lib/recipes/lookups.js';
	import RecipeFinder from '#lib/recipes/RecipeFinder.svelte';

	const searchFoodOptions = async (q: string): Promise<Option[]> =>
		(await searchFoods(q)).map(({ id, name }) => ({ id, name }));

	const suggest = async (c: FinderChoices) =>
		(await api.GET('/api/v1/recipes/suggestions', { params: { query: finderQuery(c) } })).data
			?.items;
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

<RecipeFinder
	storageKey={FINDER_KEY}
	{suggest}
	searchFoods={searchFoodOptions}
	{searchTools}
	{searchTags}
	{searchCategories}
/>
