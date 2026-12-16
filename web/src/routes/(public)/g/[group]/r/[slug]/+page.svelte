<script lang="ts">
	import { resolve } from '$app/paths';
	import { m } from '#lib/paraglide/messages.js';
	import RecipeBody from '#lib/recipes/RecipeBody.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const recipe = $derived(data.recipe);
	const group = $derived(data.group);
</script>

<svelte:head><title>{recipe.name} · {group.name} · {m.app_name()}</title></svelte:head>

<article class="grid gap-6">
	<header class="grid gap-2">
		<p class="text-sm">
			<a class="text-link underline" href={resolve('/(public)/g/[group]', { group: group.slug })}>
				{m.public_back_to_list({ group: group.name })}
			</a>
		</p>
		<h1 class="text-3xl font-semibold tracking-tight break-words">{recipe.name}</h1>
	</header>
	<RecipeBody
		{recipe}
		recipeHref={(slug: string) =>
			resolve('/(public)/g/[group]/r/[slug]', { group: group.slug, slug })}
	/>
</article>
