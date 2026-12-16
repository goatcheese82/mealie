<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { cn } from '#lib/utils.js';

	type Props = HTMLInputAttributes & {
		label: string;
		hint?: string;
		value?: string;
		/** Keeps the label for screen readers only. */
		hideLabel?: boolean;
	};
	// HTMLInputAttributes allows any data-* attribute, so rest holds any values.
	/* eslint-disable @typescript-eslint/no-unsafe-assignment */
	let {
		label,
		hint,
		id,
		class: className,
		value = $bindable(''),
		hideLabel = false,
		...rest
	}: Props = $props();
	/* eslint-enable @typescript-eslint/no-unsafe-assignment */
	const uid = $props.id();
	const inputId = $derived(id ?? uid);
</script>

<div class={cn('grid gap-1.5', className)}>
	<label for={inputId} class={cn('text-sm font-medium', hideLabel && 'sr-only')}>{label}</label>
	<input
		id={inputId}
		bind:value
		aria-describedby={hint ? `${inputId}-hint` : undefined}
		class="h-9 w-full min-w-0 rounded-md border border-input bg-card px-3 py-1 text-sm shadow-xs outline-none placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
		{...rest}
	/>
	{#if hint}
		<p id="{inputId}-hint" class="text-xs text-muted-foreground">{hint}</p>
	{/if}
</div>
