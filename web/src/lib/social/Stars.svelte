<script lang="ts">
	import Star from '@lucide/svelte/icons/star';
	import StarHalf from '@lucide/svelte/icons/star-half';
	import { cn } from '#lib/utils.js';
	import { starFill, STARS } from './marks.js';

	type Props = { rating: number; class?: string };
	let { rating, class: className }: Props = $props();
</script>

<!-- A picture only. The text next to it has the number. -->
<span class={cn('inline-flex items-center', className)} aria-hidden="true">
	{#each STARS as star (star)}
		{@const fill = starFill(rating, star)}
		<span class="relative inline-flex">
			<Star class="size-4 text-muted-foreground/40" />
			{#if fill === 'full'}
				<Star class="absolute inset-0 size-4 fill-amber-400 text-amber-500" />
			{:else if fill === 'half'}
				<StarHalf class="absolute inset-0 size-4 fill-amber-400 text-amber-500" />
			{/if}
		</span>
	{/each}
</span>
