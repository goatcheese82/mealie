<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import { m } from '#lib/paraglide/messages.js';
	import { blankRecipe, recipeBody, type Recipe } from '#lib/recipes/draft.js';
	import { applyImageChange, noImageChange } from '#lib/recipes/media.js';
	import RecipeEditor from '#lib/recipes/RecipeEditor.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	let draft = $state(blankRecipe());
	let image = $state(noImageChange());
	let error = $state('');
	// The recipe, when a save made it but the image upload failed. The next
	// save changes this recipe and does not make a second one.
	let created: Recipe | undefined;

	async function save() {
		const { data: recipe, error: err } = created
			? await api.PUT('/api/v1/recipes/{id}', {
					params: { path: { id: created.id } },
					body: recipeBody(draft, created)
				})
			: await api.POST('/api/v1/recipes', { body: recipeBody(draft) });
		error = recipe ? '' : problemMessage(err, m.error_generic());
		if (!recipe) return;
		created = recipe;
		const reason = await applyImageChange(recipe.id, image);
		if (reason) {
			error = m.recipe_image_failed({ reason });
			return;
		}
		await goto(resolve('/(app)/recipe/[slug]', { slug: recipe.slug }));
	}
</script>

<svelte:head><title>{m.recipes_new()} · {m.app_name()}</title></svelte:head>

<h1 class="text-3xl font-semibold tracking-tight">{m.recipes_new()}</h1>

<RecipeEditor
	bind:draft
	bind:image
	user={data.user}
	{error}
	onsave={save}
	oncancel={() => goto(resolve('/(app)/recipes'))}
/>
