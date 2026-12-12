<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import { m } from '#lib/paraglide/messages.js';
	import { blankRecipe, recipeBody } from '#lib/recipes/draft.js';
	import RecipeEditor from '#lib/recipes/RecipeEditor.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	let draft = $state(blankRecipe());
	let error = $state('');

	async function save() {
		const { data: recipe, error: err } = await api.POST('/api/v1/recipes', {
			body: recipeBody(draft)
		});
		error = recipe ? '' : problemMessage(err, m.error_generic());
		if (recipe) await goto(resolve('/(app)/recipe/[slug]', { slug: recipe.slug }));
	}
</script>

<svelte:head><title>{m.recipes_new()} · {m.app_name()}</title></svelte:head>

<h1 class="text-3xl font-semibold tracking-tight">{m.recipes_new()}</h1>

<RecipeEditor
	bind:draft
	user={data.user}
	{error}
	onsave={save}
	oncancel={() => goto(resolve('/(app)/recipes'))}
/>
