<script lang="ts">
	import type { Snippet } from 'svelte';
	import { resolve } from '$app/paths';
	import Clock from '@lucide/svelte/icons/clock';
	import Utensils from '@lucide/svelte/icons/utensils';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { RecipeSummary } from './draft.js';
	import { timeText } from './duration.js';
	import { markdownText } from './markdown.js';

	type Props = {
		recipe: RecipeSummary;
		/** The level of the heading with the recipe's name. */
		heading?: 'h2' | 'h3';
		/** More lines below the description. */
		children?: Snippet;
	};
	let { recipe, heading = 'h2', children }: Props = $props();
	const time = $derived(timeText(recipe.totalTime, recipe.totalSeconds, getLocale()));
</script>

<article
	class="relative flex h-full flex-col overflow-hidden rounded-xl border bg-card shadow-sm hover:bg-accent/40"
>
	<!-- The heading names the recipe, so the picture needs no text of its own. -->
	{#if recipe.image}
		<img
			src={recipe.image.small}
			alt=""
			loading="lazy"
			decoding="async"
			class="aspect-[4/3] w-full bg-muted object-cover"
		/>
	{:else}
		<div class="flex aspect-[4/3] w-full items-center justify-center bg-muted" aria-hidden="true">
			<Utensils class="size-8 text-muted-foreground/50" />
		</div>
	{/if}
	<div class="flex flex-1 flex-col gap-2 p-4">
		<svelte:element this={heading} class="font-semibold">
			<!-- The link covers the card, so the whole card is one target. -->
			<a
				href={resolve('/(app)/recipe/[slug]', { slug: recipe.slug })}
				class="after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring"
			>
				{recipe.name}
			</a>
		</svelte:element>
		{#if recipe.description}
			<p class="line-clamp-3 text-sm text-muted-foreground">{markdownText(recipe.description)}</p>
		{/if}
		{@render children?.()}
		<div class="mt-auto flex flex-wrap items-center gap-1.5 pt-1 text-xs">
			{#if time}
				<span class="mr-1 flex items-center gap-1 text-muted-foreground">
					<Clock class="size-3.5" aria-hidden="true" />
					{time}
				</span>
			{/if}
			{#each [...recipe.categories, ...recipe.tags] as t (t.id)}
				<span class="rounded-full bg-secondary px-2 py-0.5">{t.name}</span>
			{/each}
		</div>
	</div>
</article>
