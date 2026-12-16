<script lang="ts">
	import type { Snippet } from 'svelte';
	import Minus from '@lucide/svelte/icons/minus';
	import Plus from '@lucide/svelte/icons/plus';
	import type { components } from '#lib/api/schema.js';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import { lineSubstitutions, substitutionList } from '#lib/data/substitutions.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { cn } from '#lib/utils.js';
	import { NUTRIENTS } from './draft.js';
	import { timeText } from './duration.js';
	import { ingredientParts, ingredientText } from './ingredient-text.js';
	import Markdown from './Markdown.svelte';
	import { fileSize } from './media.js';
	import { nutrientLabel } from './nutrition.js';
	import { startsWithQuantity } from './parse.js';
	import { formatQuantity } from './quantity.js';
	import { stepScale } from './scale.js';

	type Props = {
		recipe: components['schemas']['RecipeOut'];
		/** How many times the recipe is made. The buttons of the ingredient list change it. */
		scale?: number;
		/**
		 * The address of the page of another recipe that an ingredient uses, from
		 * its slug. Without an address, the ingredient shows the name only.
		 */
		recipeHref?: (slug: string) => string | undefined;
		/** The address of the page that reads the ingredient lines again. Without it, the page does not offer that. */
		parseHref?: string;
		/** Shown between the head of the recipe and its ingredients. */
		children?: Snippet;
	};
	let { recipe, scale = $bindable(1), recipeHref, parseHref, children }: Props = $props();

	let have = $state<Record<string, boolean>>({});
	let done = $state<Record<string, boolean>>({});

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
	const hasHead = $derived(
		Boolean(recipe.image || recipe.description || source) ||
			times.length > 0 ||
			recipe.servings > 0 ||
			recipe.yieldQuantity > 0 ||
			Boolean(recipe.yieldText) ||
			recipe.categories.length + recipe.tags.length + recipe.tools.length > 0
	);
</script>

<!-- The parts are for a grid: the page that uses them sets the space between them. -->
{#if hasHead}
	<div class="grid gap-3">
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
				<a class="text-link underline" href={source.href} target="_blank" rel="noopener noreferrer">
					{source.hostname}
				</a>
			</p>
		{/if}
	</div>
{/if}

{@render children?.()}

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
		{#if parseHref && recipe.ingredients.some(startsWithQuantity)}
			<p class="mb-3 rounded-md bg-muted px-3 py-2 text-sm">
				{m.recipe_parse_offer()}
				<!-- The page that uses this part gives an address that is ready. -->
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
				<a class="font-medium text-link underline" href={parseHref}>{m.recipe_parse()}</a>
			</p>
		{/if}
		<ul class="grid gap-2">
			{#each recipe.ingredients as ing (ing.id)}
				{@const p = ingredientParts(ing, scale)}
				{@const subs = lineSubstitutions(ing.substitutions, ing.food?.substitutions)}
				{@const href = ing.recipe?.slug ? recipeHref?.(ing.recipe.slug) : undefined}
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
									{#if href}
										<!-- The page that uses this part gives an address that is ready. -->
										<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
										<a class="text-link underline" {href}>{p.name}</a>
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
