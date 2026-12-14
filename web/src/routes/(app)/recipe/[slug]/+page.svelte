<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import Minus from '@lucide/svelte/icons/minus';
	import Plus from '@lucide/svelte/icons/plus';
	import { api } from '#lib/api/client.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { NUTRIENTS } from '#lib/recipes/draft.js';
	import { timeText } from '#lib/recipes/duration.js';
	import { lineSubstitutions, substitutionList } from '#lib/data/substitutions.js';
	import { ingredientParts, ingredientText } from '#lib/recipes/ingredient-text.js';
	import { startsWithQuantity } from '#lib/recipes/parse.js';
	import Markdown from '#lib/recipes/Markdown.svelte';
	import { fileSize } from '#lib/recipes/media.js';
	import { nutrientLabel } from '#lib/recipes/nutrition.js';
	import { formatQuantity } from '#lib/recipes/quantity.js';
	import { stepScale } from '#lib/recipes/scale.js';
	import AddRecipes from '#lib/shopping/AddRecipes.svelte';
	import Comments from '#lib/social/Comments.svelte';
	import type { Marks } from '#lib/social/marks.js';
	import RecipeMarks from '#lib/social/RecipeMarks.svelte';
	import Timeline from '#lib/social/Timeline.svelte';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const recipe = $derived(data.recipe);

	let scale = $state(1);
	let have = $state<Record<string, boolean>>({});
	let done = $state<Record<string, boolean>>({});
	let confirming = $state(false);
	// The form that puts the ingredients on a shopping list.
	let toList = $state(false);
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

	const times = $derived(
		[
			{
				label: m.recipe_prep_time(),
				text: timeText(recipe.prepTime, recipe.prepSeconds, getLocale())
			},
			{
				label: m.recipe_cook_time(),
				text: timeText(recipe.performTime, recipe.performSeconds, getLocale())
			},
			{
				label: m.recipe_total_time(),
				text: timeText(recipe.totalTime, recipe.totalSeconds, getLocale())
			}
		].filter((t) => t.text)
	);
	const amount = (n: number) => formatQuantity(n * scale, true);
	const ingredientById = $derived(new Map(recipe.ingredients.map((i) => [i.id, i])));
	const nutrition = $derived(
		NUTRIENTS.map((n) => ({ label: nutrientLabel(n), amount: recipe.nutrition[n] ?? '' })).filter(
			(n) => n.amount
		)
	);
	const source = $derived.by(() => {
		try {
			const url = new URL(recipe.sourceUrl);
			return ['http:', 'https:'].includes(url.protocol) ? url : undefined;
		} catch {
			return undefined;
		}
	});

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
		{#if toList}
			<AddRecipes
				recipes={[{ recipeId: recipe.id, scale }]}
				listName={m.shopping_to_list_default_name()}
				onclose={() => (toList = false)}
			/>
		{/if}
		{#if recipe.image}
			<img
				src={recipe.image.medium}
				srcset="{recipe.image.small} 640w, {recipe.image.medium} 1024w, {recipe.image
					.original} 2048w"
				sizes="(min-width: 64rem) 60rem, 100vw"
				alt={m.recipe_image_alt({ name: recipe.name })}
				class="max-h-[28rem] w-full rounded-xl border bg-muted object-cover"
			/>
		{/if}
		{#if recipe.description}
			<Markdown text={recipe.description} class="text-muted-foreground" />
		{/if}
		{#if times.length > 0 || recipe.servings > 0 || recipe.yieldQuantity > 0 || recipe.yieldText}
			<dl class="flex flex-wrap gap-x-6 gap-y-2 text-sm">
				{#each times as t (t.label)}
					<div>
						<dt class="text-muted-foreground">{t.label}</dt>
						<dd class="font-medium">{t.text}</dd>
					</div>
				{/each}
				{#if recipe.servings > 0}
					<div>
						<dt class="text-muted-foreground">{m.recipe_servings()}</dt>
						<dd class="font-medium">{amount(recipe.servings)}</dd>
					</div>
				{/if}
				{#if recipe.yieldQuantity > 0 || recipe.yieldText}
					<div>
						<dt class="text-muted-foreground">{m.recipe_yield()}</dt>
						<dd class="font-medium">
							{[recipe.yieldQuantity > 0 ? amount(recipe.yieldQuantity) : '', recipe.yieldText]
								.filter(Boolean)
								.join(' ')}
						</dd>
					</div>
				{/if}
			</dl>
		{/if}
		{#if recipe.categories.length + recipe.tags.length + recipe.tools.length > 0}
			<ul class="flex flex-wrap gap-1.5 text-xs" aria-label={m.recipe_organizers()}>
				{#each recipe.categories as c (c.id)}
					<li class="rounded-full bg-primary px-2.5 py-0.5 text-primary-foreground">{c.name}</li>
				{/each}
				{#each recipe.tags as t (t.id)}
					<li class="rounded-full bg-secondary px-2.5 py-0.5">{t.name}</li>
				{/each}
				{#each recipe.tools as t (t.id)}
					<li class="rounded-full border px-2.5 py-0.5">{t.name}</li>
				{/each}
			</ul>
		{/if}
		{#if source}
			<p class="text-sm">
				{m.recipe_source()}:
				<!-- A link to another site. -->
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
				<a class="underline" href={source.href} target="_blank" rel="noopener noreferrer">
					{source.hostname}
				</a>
			</p>
		{/if}
	</header>

	<RecipeMarks
		recipeId={recipe.id}
		bind:marks
		onmade={async () => {
			await refreshMarks();
			timelineVersion++;
		}}
	/>

	<div class="grid gap-6 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
		<section aria-labelledby="ingredients-title" class="self-start rounded-xl border bg-card p-5">
			<div class="mb-3 flex flex-wrap items-center gap-2">
				<h2 id="ingredients-title" class="mr-auto text-lg font-semibold">
					{m.recipe_ingredients()}
				</h2>
				{#if recipe.ingredients.some((i) => (i.quantity ?? 0) > 0)}
					<div class="flex items-center gap-1" role="group" aria-label={m.recipe_scale()}>
						<Button
							variant="outline"
							size="icon"
							class="size-8"
							aria-label={m.recipe_scale_less()}
							onclick={() => (scale = stepScale(scale, recipe.servings, -1))}
						>
							<Minus class="size-4" aria-hidden="true" />
						</Button>
						<span class="min-w-14 text-center text-sm" aria-live="polite">
							{recipe.servings > 0
								? m.recipe_scale_servings({ count: amount(recipe.servings) })
								: m.recipe_scale_times({ scale: formatQuantity(scale, true) })}
						</span>
						<Button
							variant="outline"
							size="icon"
							class="size-8"
							aria-label={m.recipe_scale_more()}
							onclick={() => (scale = stepScale(scale, recipe.servings, 1))}
						>
							<Plus class="size-4" aria-hidden="true" />
						</Button>
					</div>
				{/if}
			</div>
			{#if recipe.ingredients.length === 0}
				<p class="text-sm text-muted-foreground">{m.recipe_no_ingredients()}</p>
			{/if}
			{#if recipe.canEdit && recipe.ingredients.some(startsWithQuantity)}
				<p class="mb-3 rounded-md bg-muted px-3 py-2 text-sm">
					{m.recipe_parse_offer()}
					<a
						class="font-medium underline"
						href="{resolve('/(app)/recipe/[slug]/edit', { slug: recipe.slug })}?parse"
					>
						{m.recipe_parse()}
					</a>
				</p>
			{/if}
			<ul class="grid gap-2">
				{#each recipe.ingredients as ing (ing.id)}
					{@const p = ingredientParts(ing, scale)}
					{@const subs = lineSubstitutions(ing.substitutions, ing.food?.substitutions)}
					{#if ing.title}
						<li class="mt-2 text-sm font-semibold first:mt-0">{ing.title}</li>
					{/if}
					<li>
						<label class="flex items-start gap-2.5">
							<input
								type="checkbox"
								class="mt-1 size-4 shrink-0 accent-primary"
								bind:checked={have[ing.id]}
							/>
							<span class={cn(have[ing.id] && 'text-muted-foreground line-through')}>
								{#if p.quantity || p.unit}
									<span class="font-semibold">
										{[p.quantity, p.unit].filter(Boolean).join(' ')}
									</span>
								{/if}
								{#if p.name}
									<!-- The comma is in CSS so that no space comes before it. -->
									<span class={cn(p.note && "after:content-[',']")}>
										{#if ing.recipe}
											<a
												class="underline"
												href={resolve('/(app)/recipe/[slug]', { slug: ing.recipe.slug })}
											>
												{p.name}
											</a>
										{:else}
											{p.name}
										{/if}
									</span>
								{/if}
								{#if p.note}
									<span class={cn(p.name && 'text-muted-foreground')}>{p.note}</span>
								{/if}
								{#if subs.length > 0}
									<span class="block text-sm text-muted-foreground">
										{m.substitution_list({ list: substitutionList(subs) })}
									</span>
								{/if}
							</span>
						</label>
					</li>
				{/each}
			</ul>
		</section>

		<section aria-labelledby="instructions-title">
			<h2 id="instructions-title" class="mb-3 text-lg font-semibold">{m.recipe_instructions()}</h2>
			{#if recipe.instructions.length === 0}
				<p class="text-sm text-muted-foreground">{m.recipe_no_instructions()}</p>
			{/if}
			<ol class="grid gap-3">
				{#each recipe.instructions as step, i (step.id)}
					{@const uses = step.ingredientIds.flatMap((id) => ingredientById.get(id) ?? [])}
					{#if step.title}
						<li class="mt-2 font-semibold first:mt-0">{step.title}</li>
					{/if}
					<li class={cn('rounded-xl border p-4', done[step.id] && 'opacity-60')}>
						<label class="mb-1 flex items-center gap-2 text-sm font-semibold">
							<input type="checkbox" class="size-4 accent-primary" bind:checked={done[step.id]} />
							{m.recipe_step_n({ n: i + 1 })}
						</label>
						<Markdown text={step.text} />
						{#if uses.length > 0}
							<p class="mt-2 text-sm text-muted-foreground">
								{uses.map((u) => ingredientText(u, scale)).join(' · ')}
							</p>
						{/if}
					</li>
				{/each}
			</ol>
		</section>
	</div>

	{#if recipe.notes.length > 0}
		<section aria-labelledby="notes-title">
			<h2 id="notes-title" class="mb-3 text-lg font-semibold">{m.recipe_notes()}</h2>
			<ul class="grid gap-3">
				{#each recipe.notes as note (note.id)}
					<li class="rounded-xl border bg-card p-4">
						{#if note.title}<h3 class="mb-1 font-semibold">{note.title}</h3>{/if}
						<Markdown text={note.text} />
					</li>
				{/each}
			</ul>
		</section>
	{/if}

	{#if recipe.settings.showAssets && recipe.assets.length > 0}
		<section aria-labelledby="files-title">
			<h2 id="files-title" class="mb-3 text-lg font-semibold">{m.recipe_files()}</h2>
			<ul class="max-w-xl divide-y rounded-xl border bg-card">
				{#each recipe.assets as asset (asset.id)}
					<li class="flex flex-wrap items-center gap-3 px-4 py-3">
						<div class="min-w-0 flex-1">
							<span class="font-medium break-words">{asset.name}</span>
							<span class="block text-xs break-all text-muted-foreground">
								{asset.fileName} · {fileSize(asset.sizeBytes, getLocale())}
							</span>
						</div>
						<!-- The server gives this address. It is a file, not a page of the app. -->
						<!-- eslint-disable svelte/no-navigation-without-resolve -->
						<a
							href={asset.url}
							download={asset.fileName}
							class={buttonVariants({ variant: 'outline', size: 'sm' })}
							aria-label={m.recipe_file_download_named({ name: asset.name })}
						>
							<!-- eslint-enable svelte/no-navigation-without-resolve -->
							{m.recipe_file_download()}
						</a>
					</li>
				{/each}
			</ul>
		</section>
	{/if}

	{#if recipe.settings.showNutrition && nutrition.length > 0}
		<section aria-labelledby="nutrition-title">
			<h2 id="nutrition-title" class="mb-1 text-lg font-semibold">{m.recipe_nutrition()}</h2>
			<p class="mb-3 text-sm text-muted-foreground">{m.recipe_nutrition_hint()}</p>
			<dl class="grid max-w-sm grid-cols-[1fr_auto] gap-x-6 gap-y-1 text-sm">
				{#each nutrition as n (n.label)}
					<dt>{n.label}</dt>
					<dd class="text-right font-medium">{n.amount}</dd>
				{/each}
			</dl>
		</section>
	{/if}

	<section aria-labelledby="timeline-title" class="grid max-w-3xl gap-3">
		<div class="flex flex-wrap items-baseline gap-x-4 gap-y-1">
			<h2 id="timeline-title" class="text-lg font-semibold">{m.timeline_title()}</h2>
			<a
				href={resolve('/(app)/timeline')}
				class="text-sm text-primary underline-offset-4 hover:underline"
			>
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
