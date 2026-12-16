<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.js';

	type Props = {
		title: string;
		description?: string;
		/** A few words on what the card holds. They show when the card is closed too. */
		status?: string;
		open?: boolean;
		id?: string;
		class?: string;
		children: Snippet;
	};
	let {
		title,
		description,
		status,
		open = $bindable(false),
		id,
		class: className,
		children
	}: Props = $props();
</script>

<!-- A card that a person can close. For the parts of a form that few people fill in. -->
<details
	{id}
	bind:open
	class={cn('group rounded-xl border bg-card text-card-foreground shadow-sm', className)}
>
	<summary
		class="flex cursor-pointer list-none items-center gap-3 rounded-xl p-4 outline-none focus-visible:ring-2 focus-visible:ring-ring sm:px-6 [&::-webkit-details-marker]:hidden"
	>
		<h2 class="mr-auto text-lg font-semibold">{title}</h2>
		{#if status}<span class="text-sm text-muted-foreground">{status}</span>{/if}
		<ChevronDown
			class="size-5 shrink-0 text-muted-foreground transition-transform group-open:rotate-180"
			aria-hidden="true"
		/>
	</summary>
	<div class="px-4 pb-4 sm:px-6 sm:pb-6">
		{#if description}
			<p class="mb-4 text-sm text-muted-foreground">{description}</p>
		{/if}
		{@render children()}
	</div>
</details>
