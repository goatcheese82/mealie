<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import type { Snippet } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';

	type Props = {
		label: string;
		/** The first page of the section. The name is a link to it. */
		href: string;
		/** The page that is open belongs to this section. */
		current?: boolean;
		open: boolean;
		onopen: (open: boolean) => void;
		/** The side of the bar that the menu lines up with. */
		align?: 'start' | 'end';
		/** What the link shows, when it is more than the name. */
		link?: Snippet;
		children: Snippet;
	};
	let {
		label,
		href,
		current = false,
		open,
		onopen,
		align = 'start',
		link,
		children
	}: Props = $props();

	const id = $props.id();
	let root = $state<HTMLElement>();
	let trigger = $state<HTMLButtonElement>();

	// A click or a tap outside the menu closes it.
	$effect(() => {
		if (!open) return;
		const onPointerDown = (e: PointerEvent) => {
			if (e.target instanceof Node && !root?.contains(e.target)) onopen(false);
		};
		document.addEventListener('pointerdown', onPointerDown);
		return () => document.removeEventListener('pointerdown', onPointerDown);
	});

	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape' || !open) return;
		e.stopPropagation();
		onopen(false);
		trigger?.focus();
	}

	// The menu closes when the keyboard focus leaves it.
	function onfocusout(e: FocusEvent) {
		if (open && e.relatedTarget instanceof Node && !root?.contains(e.relatedTarget)) onopen(false);
	}

	const ring = 'outline-none focus-visible:ring-2 focus-visible:ring-sidebar-ring';
</script>

<!-- The keys and the focus of the link and the buttons inside come up to this element. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="relative" bind:this={root} {onkeydown} {onfocusout}>
	<div
		class={cn(
			'flex items-stretch rounded-md border-b-2 border-transparent text-sm',
			current &&
				'border-sidebar-primary bg-sidebar-accent font-medium text-sidebar-accent-foreground'
		)}
	>
		<!-- The address comes from resolve() in AppNav. -->
		<!-- eslint-disable svelte/no-navigation-without-resolve -->
		<a
			{href}
			aria-current={current ? 'true' : undefined}
			class={cn('flex items-center rounded-l-md py-1.5 pr-1 pl-2.5 hover:bg-sidebar-accent', ring)}
		>
			{#if link}{@render link()}{:else}{label}{/if}
		</a>
		<!-- eslint-enable svelte/no-navigation-without-resolve -->
		<button
			type="button"
			bind:this={trigger}
			aria-expanded={open}
			aria-controls={id}
			aria-label={m.nav_open_menu({ section: label })}
			class={cn(
				'flex items-center rounded-r-md pr-2 pl-1 hover:bg-sidebar-accent',
				open && 'bg-sidebar-accent',
				ring
			)}
			onclick={() => onopen(!open)}
		>
			<ChevronDown
				class={cn('size-4 transition-transform', open && 'rotate-180')}
				aria-hidden="true"
			/>
		</button>
	</div>
	<div
		{id}
		hidden={!open}
		class={cn(
			'absolute top-full z-30 mt-1.5 w-max max-w-[calc(100vw-2rem)] min-w-56 rounded-lg border bg-popover p-1.5 text-sm text-popover-foreground shadow-lg',
			align === 'end' ? 'right-0' : 'left-0'
		)}
	>
		{@render children()}
	</div>
</div>
