<script lang="ts">
	import Search from '@lucide/svelte/icons/search';
	import X from '@lucide/svelte/icons/x';
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';

	type Props = {
		/** The name of the field for a screen reader. The field shows no label. */
		label: string;
		value: string;
		/** Gets the text after each change, also the empty text of the clear button. */
		onsearch: (value: string) => void;
		placeholder?: string;
		class?: string;
	};
	let { label, value, onsearch, placeholder, class: className }: Props = $props();

	let field = $state<HTMLInputElement>();

	function clear() {
		onsearch('');
		field?.focus();
	}
</script>

<div class={cn('relative', className)}>
	<Search
		class="pointer-events-none absolute top-1/2 left-3.5 size-5 -translate-y-1/2 text-muted-foreground"
		aria-hidden="true"
	/>
	<!-- The clear button of this field replaces the one that some browsers add. -->
	<input
		bind:this={field}
		type="search"
		aria-label={label}
		{value}
		{placeholder}
		enterkeyhint="search"
		autocomplete="off"
		oninput={(e) => onsearch(e.currentTarget.value)}
		class="h-12 w-full min-w-0 rounded-xl border border-input bg-card pr-12 pl-11 text-base shadow-xs outline-none placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-search-cancel-button]:appearance-none"
	/>
	{#if value}
		<button
			type="button"
			aria-label={m.search_clear()}
			onclick={clear}
			class="absolute top-1/2 right-2 flex size-8 -translate-y-1/2 items-center justify-center rounded-full text-muted-foreground outline-none hover:bg-accent hover:text-accent-foreground focus-visible:ring-2 focus-visible:ring-ring"
		>
			<X class="size-4" aria-hidden="true" />
		</button>
	{/if}
</div>
