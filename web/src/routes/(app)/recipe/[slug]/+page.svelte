<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import type { components } from '#lib/api/schema.js';
	import RecipeActions from '#lib/integrations/RecipeActions.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import RecipeBody from '#lib/recipes/RecipeBody.svelte';
	import ShareLinks from '#lib/sharing/ShareLinks.svelte';
	import AddRecipes from '#lib/shopping/AddRecipes.svelte';
	import Comments from '#lib/social/Comments.svelte';
	import type { Marks } from '#lib/social/marks.js';
	import RecipeMarks from '#lib/social/RecipeMarks.svelte';
	import Timeline from '#lib/social/Timeline.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const recipe = $derived(data.recipe);

	let scale = $state(1);
	let confirming = $state(false);
	// The form that puts the ingredients on a shopping list.
	let toList = $state(false);
	// The part with the share links of the recipe.
	let sharing = $state(false);
	// The recipe actions of the household, and the part that shows them.
	let actions = $state<components['schemas']['RecipeActionOut'][]>([]);
	let canEditActions = $state(false);
	let acting = $state(false);
	void api
		.GET('/api/v1/recipe-actions')
		.catch(() => undefined)
		.then((r) => {
			actions = r?.data?.items ?? [];
			canEditActions = r?.data?.canEdit ?? false;
		});
	let error = $state('');
	// The marks of the page start with the marks of the recipe. A new rating,
	// a favorite or "I made this" changes them, and another recipe resets them.
	const NO_MARKS: Marks = { ratingCount: 0, favorite: false, timesMade: 0 };
	let marks = $derived(recipe.marks ?? NO_MARKS);
	// A new number makes the timeline of the page load again.
	let timelineVersion = $state(0);

	/** Reads the marks again: after a change of the timeline, "last made" can be another day. */
	async function refreshMarks() {
		const result = await api
			.GET('/api/v1/recipes/{id}', { params: { path: { id: recipe.id } } })
			.catch(() => undefined);
		if (result?.data?.marks) marks = result.data.marks;
	}

	async function remove() {
		const { response } = await api.DELETE('/api/v1/recipes/{id}', {
			params: { path: { id: recipe.id } }
		});
		if (response.ok) await goto(resolve('/(app)/recipes'));
		else error = m.error_generic();
	}
</script>

<svelte:head><title>{recipe.name} · {m.app_name()}</title></svelte:head>

<article class="grid gap-6">
	<header class="grid gap-3">
		<div class="flex flex-wrap items-start gap-2">
			<h1 class="mr-auto text-3xl font-semibold tracking-tight">{recipe.name}</h1>
			{#if confirming}
				<span class="self-center text-sm">{m.data_delete_confirm({ name: recipe.name })}</span>
				<Button variant="destructive" onclick={remove}>{m.data_delete()}</Button>
				<Button variant="outline" onclick={() => (confirming = false)}>{m.cancel()}</Button>
			{:else}
				{#if recipe.canEdit}
					<a
						href={resolve('/(app)/recipe/[slug]/edit', { slug: recipe.slug })}
						class={buttonVariants({ variant: 'outline' })}
					>
						{m.data_edit()}
					</a>
				{/if}
				<!-- The server gives this file. It is not a page of the app. -->
				<!-- eslint-disable svelte/no-navigation-without-resolve -->
				<a
					href="/api/v1/recipes/{recipe.id}/export/recipe.zip"
					download="{recipe.slug}.zip"
					class={buttonVariants({ variant: 'outline' })}
					aria-label={m.recipe_export_named({ name: recipe.name })}
				>
					<!-- eslint-enable svelte/no-navigation-without-resolve -->
					{m.recipe_export()}
				</a>
				<Button variant="outline" aria-expanded={sharing} onclick={() => (sharing = !sharing)}>
					{m.share_button()}
				</Button>
				{#if actions.length > 0}
					<Button variant="outline" aria-expanded={acting} onclick={() => (acting = !acting)}>
						{m.actions_button()}
					</Button>
				{/if}
				{#if recipe.ingredients.length > 0}
					<Button variant="outline" aria-expanded={toList} onclick={() => (toList = !toList)}>
						{m.recipe_to_list()}
					</Button>
				{/if}
				{#if recipe.canDelete}
					<Button variant="outline" onclick={() => (confirming = true)}>{m.data_delete()}</Button>
				{/if}
			{/if}
		</div>
		{#if error}<Alert tone="error">{error}</Alert>{/if}
		{#if sharing}
			<ShareLinks
				recipeId={recipe.id}
				recipeSlug={recipe.slug}
				isPublic={recipe.settings.public}
				onclose={() => (sharing = false)}
			/>
		{/if}
		{#if acting}
			<RecipeActions
				{actions}
				{recipe}
				{scale}
				canEdit={canEditActions}
				onclose={() => (acting = false)}
			/>
		{/if}
		{#if toList}
			<AddRecipes
				recipes={[{ recipeId: recipe.id, scale }]}
				listName={m.shopping_to_list_default_name()}
				onclose={() => (toList = false)}
			/>
		{/if}
	</header>

	<RecipeBody
		{recipe}
		bind:scale
		recipeHref={(slug: string) => resolve('/(app)/recipe/[slug]', { slug })}
		parseHref={recipe.canEdit
			? `${resolve('/(app)/recipe/[slug]/edit', { slug: recipe.slug })}?parse`
			: undefined}
	>
		<RecipeMarks
			recipeId={recipe.id}
			bind:marks
			onmade={async () => {
				await refreshMarks();
				timelineVersion++;
			}}
		/>
	</RecipeBody>

	<section aria-labelledby="timeline-title" class="grid max-w-3xl gap-3">
		<div class="flex flex-wrap items-baseline gap-x-4 gap-y-1">
			<h2 id="timeline-title" class="text-lg font-semibold">{m.timeline_title()}</h2>
			<a href={resolve('/(app)/timeline')} class="text-sm text-link underline underline-offset-4">
				{m.timeline_all_recipes()}
			</a>
		</div>
		<Timeline
			recipeId={recipe.id}
			limit={10}
			version={timelineVersion}
			empty={m.timeline_empty()}
			onchanged={refreshMarks}
		/>
	</section>

	<Comments recipeId={recipe.id} off={recipe.settings.disableComments} />
</article>
