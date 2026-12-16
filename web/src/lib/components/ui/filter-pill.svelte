<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.js';

	type Props = {
		/** The text on the button. It says the choice when there is one. */
		label: string;
		/** A part of the name that only a screen reader gets, before the label. */
		prefix?: string;
		/** True when the filter has a choice. The button is filled then. */
		active?: boolean;
		/** The side of the button that the panel lines up with, on a wide screen. */
		align?: 'start' | 'end';
		icon?: Snippet;
		/**
		 * The content of the panel: a fieldset whose legend names it. It gets a
		 * function that closes the panel.
		 */
		children: Snippet<[() => void]>;
		class?: string;
	};
	let {
		label,
		prefix,
		active = false,
		align = 'start',
		icon,
		children,
		class: className
	}: Props = $props();

	const id = $props.id();
	let open = $state(false);
	let root = $state<HTMLElement>();
	let trigger = $state<HTMLButtonElement>();

	function close() {
		open = false;
		trigger?.focus();
	}

	// A click or a tap outside the panel closes it.
	$effect(() => {
		if (!open) return;
		const onPointerDown = (e: PointerEvent) => {
			if (e.target instanceof Node && !root?.contains(e.target)) open = false;
		};
		document.addEventListener('pointerdown', onPointerDown);
		return () => document.removeEventListener('pointerdown', onPointerDown);
	});

	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape' || !open) return;
		e.stopPropagation();
		close();
	}

	// The panel closes when the keyboard focus leaves it.
	function onfocusout(e: FocusEvent) {
		if (open && e.relatedTarget instanceof Node && !root?.contains(e.relatedTarget)) open = false;
	}
</script>

<!--
	On a phone the panel is as wide as the row of the pills, so the row must be
	"relative". On a wide screen the panel hangs below its own button.
-->
<div
	bind:this={root}
	class={cn('sm:relative', className)}
	{onkeydown}
	{onfocusout}
	role="presentation"
>
	<button
		bind:this={trigger}
		type="button"
		aria-expanded={open}
		aria-controls={id}
		onclick={() => (open = !open)}
		class={cn(
			'flex h-10 max-w-full items-center gap-1.5 rounded-full border px-3.5 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
			active
				? 'border-primary bg-primary text-primary-foreground'
				: 'border-input bg-card hover:bg-accent hover:text-accent-foreground'
		)}
	>
		{@render icon?.()}
		{#if prefix}<span class="sr-only">{prefix}</span>{/if}
		<span class="truncate">{label}</span>
		<ChevronDown
			class={cn('size-4 shrink-0 transition-transform', open && 'rotate-180')}
			aria-hidden="true"
		/>
	</button>
	<div
		{id}
		hidden={!open}
		class={cn(
			'absolute top-full right-0 left-0 z-20 mt-2 rounded-xl border bg-popover p-2 text-popover-foreground shadow-lg sm:w-72',
			align === 'end' ? 'sm:left-auto' : 'sm:right-auto'
		)}
	>
		{#if open}{@render children(close)}{/if}
	</div>
</div>
