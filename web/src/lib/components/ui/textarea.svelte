<script lang="ts">
	import type { HTMLTextareaAttributes } from 'svelte/elements';
	import { cn } from '#lib/utils.js';

	type Props = HTMLTextareaAttributes & {
		label: string;
		hint?: string;
		value?: string;
		/** Keeps the label for screen readers only. */
		hideLabel?: boolean;
		/** Makes the field as tall as its text, in the browsers that can. */
		grow?: boolean;
	};
	let {
		label,
		hint,
		id,
		class: className,
		value = $bindable(''),
		hideLabel = false,
		grow = false,
		rows = 3,
		...rest
	}: Props = $props();
	const uid = $props.id();
	const inputId = $derived(id ?? uid);
</script>

<div class={cn('grid gap-1.5', className)}>
	<label for={inputId} class={cn('text-sm font-medium', hideLabel && 'sr-only')}>{label}</label>
	<textarea
		id={inputId}
		bind:value
		{rows}
		aria-describedby={hint ? `${inputId}-hint` : undefined}
		class={cn(
			'min-h-9 rounded-md border border-input bg-card px-3 py-2 text-sm shadow-xs outline-none placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50',
			grow && 'field-sizing-content min-h-20'
		)}
		{...rest}></textarea>
	{#if hint}
		<p id="{inputId}-hint" class="text-xs text-muted-foreground">{hint}</p>
	{/if}
</div>
