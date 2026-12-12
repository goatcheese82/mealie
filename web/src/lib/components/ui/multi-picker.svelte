<script lang="ts" generics="T extends { id: string; name: string }">
	import X from '@lucide/svelte/icons/x';
	import { m } from '#lib/paraglide/messages.js';
	import Picker from './picker.svelte';

	type Props = {
		label: string;
		values: T[];
		search: (q: string) => Promise<T[]>;
		create?: (name: string) => Promise<T | undefined>;
		placeholder?: string;
		class?: string;
	};
	let {
		label,
		values = $bindable([]),
		search,
		create,
		placeholder,
		class: className
	}: Props = $props();

	// The list does not offer what is already picked.
	const searchRest = async (q: string) => {
		const picked = new Set(values.map((v) => v.id));
		return (await search(q)).filter((o) => !picked.has(o.id));
	};

	function add(option: T | null) {
		if (option && !values.some((v) => v.id === option.id)) values = [...values, option];
	}
</script>

<div class={className}>
	<Picker {label} search={searchRest} {create} onpick={add} clearOnPick {placeholder} />
	{#if values.length > 0}
		<ul class="mt-2 flex flex-wrap gap-1.5" aria-label={label}>
			{#each values as v (v.id)}
				<li class="flex items-center gap-1 rounded-full bg-secondary py-0.5 pr-1 pl-2.5 text-sm">
					{v.name}
					<button
						type="button"
						class="rounded-full p-0.5 hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
						aria-label={m.picker_remove({ name: v.name })}
						onclick={() => (values = values.filter((x) => x.id !== v.id))}
					>
						<X class="size-3.5" aria-hidden="true" />
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</div>
