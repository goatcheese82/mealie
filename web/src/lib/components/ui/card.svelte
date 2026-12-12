<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.js';

	type Props = { title?: string; description?: string; class?: string; children: Snippet };
	let { title, description, class: className, children }: Props = $props();
</script>

<section class={cn('rounded-xl border bg-card p-6 text-card-foreground shadow-sm', className)}>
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
