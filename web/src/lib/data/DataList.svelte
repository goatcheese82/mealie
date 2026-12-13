<script lang="ts" generics="T extends { id: string }">
	import type { Snippet } from 'svelte';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PagedList } from './paged-list.svelte.js';

	type Props = {
		list: PagedList<T>;
		/** Controls beside the search box, such as a filter. */
		filters?: Snippet;
		row: Snippet<[T]>;
	};
	let { list, filters, row }: Props = $props();
	const searchId = $props.id();
</script>

<div class="grid gap-4">
	<div class="flex flex-wrap items-end gap-3">
		<div class="grid min-w-48 flex-1 gap-1.5">
			<label for={searchId} class="text-sm font-medium">{m.data_search()}</label>
			<input
				id={searchId}
				type="search"
				value={list.q}
				oninput={(e) => list.search(e.currentTarget.value)}
				class="h-9 rounded-md border border-input bg-transparent px-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
			/>
		</div>
		{@render filters?.()}
	</div>

	{#if list.failed}
		<Alert tone="error">{m.error_generic()}</Alert>
	{:else if list.items.length === 0 && !list.loading}
		<p class="text-sm text-muted-foreground">
			{list.q.trim() ? m.data_no_matches() : m.data_empty()}
		</p>
	{:else}
		<ul class="divide-y" aria-busy={list.loading}>
			{#each list.items as item (item.id)}
				<li class="py-3">{@render row(item)}</li>
			{/each}
		</ul>
	{/if}

	{#if list.nextCursor}
		<Button
			variant="outline"
			class="justify-self-start"
			disabled={list.loading}
			onclick={() => list.more()}
		>
			{m.data_load_more()}
		</Button>
	{/if}
</div>
