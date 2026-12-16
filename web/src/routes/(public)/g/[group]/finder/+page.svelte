<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { Option, RecipeSummary } from '#lib/recipes/draft.js';
	import { publicFinderKey, publicFinderQuery, type FinderChoices } from '#lib/recipes/finder.js';
	import RecipeFinder from '#lib/recipes/RecipeFinder.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const group = $derived(data.group);

	// The foods of a group come once, when the first search for a food needs them.
	let foods: Promise<Option[]> | undefined;
	let foodsOf = '';
	function allFoods(): Promise<Option[]> {
		if (foodsOf !== group.slug) foods = undefined;
		foodsOf = group.slug;
		foods ??= api
			.GET('/api/v1/public/groups/{group}/foods', { params: { path: { group: group.slug } } })
			.then(({ data: found }) => {
				if (!found) throw new Error('foods');
				return found.items.map(({ id, name }) => ({ id, name }));
			})
			.catch((err: unknown) => {
				foods = undefined;
				throw err;
			});
		return foods;
	}

	/** Searches a list by name. */
	const within = (all: () => Promise<Option[]>) => async (q: string) => {
		const text = q.trim().toLocaleLowerCase();
		return (await all()).filter((o) => o.name.toLocaleLowerCase().includes(text));
	};

	const recipeHref = (r: RecipeSummary) =>
		resolve('/(public)/g/[group]/r/[slug]', { group: group.slug, slug: r.slug });

	const suggest = async (c: FinderChoices) =>
		(
			await api.GET('/api/v1/public/groups/{group}/suggestions', {
				params: { path: { group: group.slug }, query: publicFinderQuery(c) }
			})
		).data?.items;
</script>

<svelte:head><title>{m.public_finder()} · {group.name} · {m.app_name()}</title></svelte:head>

<div class="flex flex-wrap items-center gap-3">
	<div class="mr-auto">
		<h1 class="text-3xl font-semibold tracking-tight">{m.public_finder()}</h1>
		<p class="mt-1 text-sm text-muted-foreground">
			{m.public_finder_intro({ group: group.name })}
		</p>
	</div>
	<a
		href={resolve('/(public)/g/[group]', { group: group.slug })}
		class={buttonVariants({ variant: 'outline' })}
	>
		{m.public_all_recipes()}
	</a>
</div>

{#key group.slug}
	<RecipeFinder
		storageKey={publicFinderKey(group.slug)}
		{suggest}
		onHand={false}
		searchFoods={within(allFoods)}
		searchTools={within(() => Promise.resolve(group.tools))}
		searchTags={within(() => Promise.resolve(group.tags))}
		searchCategories={within(() => Promise.resolve(group.categories))}
		{recipeHref}
	/>
{/key}
