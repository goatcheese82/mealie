<script lang="ts">
	import Heart from '@lucide/svelte/icons/heart';
	import Star from '@lucide/svelte/icons/star';
	import StarHalf from '@lucide/svelte/icons/star-half';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { cn } from '#lib/utils.js';
	import EventForm from './EventForm.svelte';
	import { dayText, ratingText, starFill, STARS, type Marks } from './marks.js';
	import Stars from './Stars.svelte';

	type Props = {
		recipeId: string;
		marks: Marks;
		/** After "I made this": "last made" changed, and the timeline has a new entry. */
		onmade: () => void | Promise<void>;
	};
	let { recipeId, marks = $bindable(), onmade }: Props = $props();

	let making = $state(false);
	let busy = $state(false);
	let error = $state('');
	const titleId = $props.id();
	const mine = $derived(marks.myRating ?? 0);

	/** Runs one change and shows the marks that the server answers with. */
	async function change(request: Promise<{ data?: Marks; error?: unknown }>) {
		busy = true;
		error = '';
		const result = await request.catch(() => undefined);
		busy = false;
		if (result?.data) marks = result.data;
		else error = problemMessage(result?.error, m.error_generic());
	}

	const path = $derived({ params: { path: { id: recipeId } } });
	const favorite = (on: boolean) =>
		change(
			on
				? api.PUT('/api/v1/recipes/{id}/favorite', path)
				: api.DELETE('/api/v1/recipes/{id}/favorite', path)
		);
	const rate = (rating: number) =>
		change(api.PUT('/api/v1/recipes/{id}/rating', { ...path, body: { rating } }));
	const unrate = () => change(api.DELETE('/api/v1/recipes/{id}/rating', path));
</script>

<section class="grid gap-3 rounded-xl border bg-card p-4" aria-label={m.marks_title()}>
	<div class="flex flex-wrap items-center gap-x-6 gap-y-3">
		<Button variant="outline" disabled={busy} onclick={() => favorite(!marks.favorite)}>
			<Heart
				class={cn('size-4', marks.favorite && 'fill-rose-500 text-rose-500')}
				aria-hidden="true"
			/>
			{marks.favorite ? m.marks_favorite_remove() : m.marks_favorite_add()}
		</Button>
		<div class="flex flex-wrap items-center gap-1" role="group" aria-labelledby={titleId}>
			<span id={titleId} class="mr-1 text-sm font-medium">{m.marks_my_rating()}</span>
			{#each STARS as star (star)}
				{@const fill = starFill(mine, star)}
				<button
					type="button"
					class="relative inline-flex size-9 items-center justify-center rounded-md outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
					aria-label={m.marks_rate({ count: star })}
					aria-pressed={mine === star}
					disabled={busy}
					onclick={() => rate(star)}
				>
					<Star class="size-5 text-muted-foreground" aria-hidden="true" />
					{#if fill === 'full'}
						<Star class="absolute size-5 fill-amber-400 text-amber-500" aria-hidden="true" />
					{:else if fill === 'half'}
						<StarHalf class="absolute size-5 fill-amber-400 text-amber-500" aria-hidden="true" />
					{/if}
				</button>
			{/each}
			{#if marks.myRating !== undefined}
				<Button variant="ghost" size="sm" disabled={busy} onclick={unrate}>
					{m.marks_rating_clear()}
				</Button>
			{/if}
		</div>
		<p class="flex flex-wrap items-center gap-1.5 text-sm text-muted-foreground">
			{#if marks.rating !== undefined}
				<Stars rating={marks.rating} />
				{m.marks_average({
					rating: ratingText(marks.rating, getLocale()),
					count: marks.ratingCount
				})}
			{:else}
				{m.marks_no_ratings()}
			{/if}
		</p>
	</div>
	<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
		<Button variant="outline" aria-expanded={making} onclick={() => (making = !making)}>
			{m.made_button()}
		</Button>
		<p class="text-sm text-muted-foreground">
			{#if marks.lastMade}
				{m.made_last({ day: dayText(marks.lastMade, getLocale()), count: marks.timesMade })}
			{:else}
				{m.made_never()}
			{/if}
		</p>
	</div>
	{#if error}<Alert tone="error">{error}</Alert>{/if}
	{#if making}
		<EventForm
			{recipeId}
			onsaved={async () => {
				making = false;
				await onmade();
			}}
			oncancel={() => (making = false)}
		/>
	{/if}
</section>
