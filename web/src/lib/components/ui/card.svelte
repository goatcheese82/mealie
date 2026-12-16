<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.js';

	type Props = {
		title?: string;
		description?: string;
		id?: string;
		class?: string;
		children: Snippet;
	};
	let { title, description, id, class: className, children }: Props = $props();
</script>

<section
	{id}
	class={cn('rounded-xl border bg-card p-4 text-card-foreground shadow-sm sm:p-6', className)}
>
	{#if title}
		<h2 class="text-lg font-semibold">{title}</h2>
	{/if}
	{#if description}
		<p class="mt-1 text-sm text-muted-foreground">{description}</p>
	{/if}
	<div class={title || description ? 'mt-4' : ''}>
		{@render children()}
	</div>
</section>
