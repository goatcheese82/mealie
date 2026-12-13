<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.js';

	type Props = { label: string; value?: string; class?: string; children: Snippet };
	let { label, value = $bindable(''), class: className, children }: Props = $props();
	const id = $props.id();
</script>

<div class={cn('grid gap-1.5', className)}>
	<label for={id} class="text-sm font-medium">{label}</label>
	<select
		{id}
		bind:value
		class="h-9 w-full min-w-0 rounded-md border border-input bg-transparent px-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
	>
		{@render children()}
	</select>
</div>
