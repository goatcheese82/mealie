<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { cn } from '#lib/utils.js';

	type Props = HTMLInputAttributes & { label: string; hint?: string; value?: string };
	// HTMLInputAttributes allows any data-* attribute, so rest holds any values.
	// eslint-disable-next-line @typescript-eslint/no-unsafe-assignment
	let { label, hint, id, class: className, value = $bindable(''), ...rest }: Props = $props();
	const uid = $props.id();
	const inputId = $derived(id ?? uid);
</script>

<div class={cn('grid gap-1.5', className)}>
	<label for={inputId} class="text-sm font-medium">{label}</label>
	<input
		id={inputId}
		bind:value
		aria-describedby={hint ? `${inputId}-hint` : undefined}
		class="h-9 w-full min-w-0 rounded-md border border-input bg-transparent px-3 py-1 text-sm shadow-xs outline-none placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
		{...rest}
	/>
	{#if hint}
		<p id="{inputId}-hint" class="text-xs text-muted-foreground">{hint}</p>
	{/if}
</div>
