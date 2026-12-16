<script lang="ts" generics="T extends { id: string; name: string }">
	import { m } from '#lib/paraglide/messages.js';

	type Props = {
		/** The name of the list, such as "Tags". */
		label: string;
		/** What the picked items do to the result, in one sentence. */
		hint?: string;
		values: T[];
		/** Finds the items for a search text. `count` shows after the name. */
		load: (q: string) => Promise<(T & { count?: number })[]>;
	};
	let { label, hint, values = $bindable([]), load }: Props = $props();

	/** With more items than this, the list gets a field to search it. */
	const SEARCH_FROM = 8;

	let q = $state('');
	let found = $state<(T & { count?: number })[]>([]);
	let loaded = $state(false);
	let searchable = $state(false);
	let run = 0;

	// Loads at the start, and again after a pause in typing.
	$effect(() => {
		const text = q.trim();
		const mine = ++run;
		const timer = setTimeout(
			() => {
				void load(text).then((items) => {
					if (mine !== run) return;
					found = items;
					if (text === '' && items.length > SEARCH_FROM) searchable = true;
					loaded = true;
				});
			},
			loaded ? 200 : 0
		);
		return () => clearTimeout(timer);
	});

	// Without a search text, a picked item that the first page does not have is first.
	const rows = $derived.by(() => {
		if (q.trim() !== '') return found;
		const there = new Set(found.map((o) => o.id));
		return [...values.filter((v) => !there.has(v.id)), ...found] as (T & { count?: number })[];
	});

	const picked = $derived(new Set(values.map((v) => v.id)));

	function toggle(option: T, on: boolean) {
		const rest = values.filter((v) => v.id !== option.id);
		values = on ? [...rest, option] : rest;
	}
</script>

<fieldset class="grid gap-1">
	<legend class="sr-only">{label}</legend>
	{#if hint}<p class="px-2 pt-1 text-xs text-muted-foreground">{hint}</p>{/if}
	{#if searchable}
		<input
			type="search"
			aria-label={m.filter_find({ list: label })}
			placeholder={m.filter_find({ list: label })}
			bind:value={q}
			autocomplete="off"
			class="mx-1 mt-1 h-9 min-w-0 rounded-md border border-input bg-card px-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
		/>
	{/if}
	<div class="grid max-h-64 overflow-y-auto overscroll-contain" aria-busy={!loaded}>
		{#each rows as option (option.id)}
			<label
				class="flex min-h-10 cursor-pointer items-center gap-2.5 rounded-md px-2 text-sm hover:bg-accent hover:text-accent-foreground has-checked:font-medium"
			>
				<input
					type="checkbox"
					class="size-4 shrink-0 accent-primary"
					checked={picked.has(option.id)}
					onchange={(e) => toggle(option, e.currentTarget.checked)}
				/>
				<span class="min-w-0 flex-1 break-words">{option.name}</span>
				{#if option.count !== undefined}
					<span class="text-xs font-normal text-muted-foreground tabular-nums">{option.count}</span>
				{/if}
			</label>
		{:else}
			{#if loaded}
				<p class="px-2 py-2 text-sm text-muted-foreground">
					{q.trim() ? m.filter_no_matches() : m.filter_empty()}
				</p>
			{/if}
		{/each}
	</div>
	{#if values.length > 0}
		<button
			type="button"
			class="mt-1 justify-self-start rounded-md px-2 py-1.5 text-sm text-link underline outline-none focus-visible:ring-2 focus-visible:ring-ring"
			onclick={() => (values = [])}
		>
			{m.filter_clear()}
		</button>
	{/if}
</fieldset>
