<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { recipeBody, recipeDraft } from '#lib/recipes/draft.js';
	import { applyImageChange, noImageChange } from '#lib/recipes/media.js';
	import RecipeEditor from '#lib/recipes/RecipeEditor.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	// The form starts from the recipe as it was when the page opened.
	// svelte-ignore state_referenced_locally
	let draft = $state(recipeDraft(data.recipe));
	let image = $state(noImageChange());
	let error = $state('');

	const view = (slug: string) => resolve('/(app)/recipe/[slug]', { slug });

	async function save() {
		const { data: recipe, error: err } = await api.PUT('/api/v1/recipes/{id}', {
			params: { path: { id: data.recipe.id } },
			body: recipeBody(draft, data.recipe)
		});
		error = recipe ? '' : problemMessage(err, m.error_generic());
		if (!recipe) return;
		const reason = await applyImageChange(recipe.id, image);
		if (reason) {
			error = m.recipe_image_failed({ reason });
			return;
		}
		// The slug follows the name, so the address can change. Load the saved recipe again.
		await goto(view(recipe.slug), { refreshAll: true });
	}
</script>

<svelte:head>
	<title>{m.recipe_edit_title({ name: data.recipe.name })} · {m.app_name()}</title>
</svelte:head>

<h1 class="text-3xl font-semibold tracking-tight">
	{m.recipe_edit_title({ name: data.recipe.name })}
</h1>

{#if data.recipe.canEdit}
	<RecipeEditor
		bind:draft
		bind:image
		user={data.user}
		saved={data.recipe}
		{error}
		onsave={save}
		oncancel={() => goto(view(data.recipe.slug), { refreshAll: true })}
		parseIngredients={page.url.searchParams.has('parse')}
	/>
{:else}
	<Alert tone="error">{m.recipe_cannot_edit()}</Alert>
	<p><a class="text-link underline" href={view(data.recipe.slug)}>{m.recipe_back()}</a></p>
{/if}
