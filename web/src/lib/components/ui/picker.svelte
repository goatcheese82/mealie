<script lang="ts" generics="T extends { id: string; name: string }">
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';

	type Props = {
		label: string;
		/** Keeps the label for screen readers only. */
		hideLabel?: boolean;
		value?: T | null;
		/** Finds the items that match the text. */
		search: (q: string) => Promise<T[]>;
		/** Makes a new item with this name. Leave out when the user cannot add items. */
		create?: (name: string) => Promise<T | undefined>;
		/** Called when the user picks an item or clears the field. */
		onpick?: (value: T | null) => void;
		/** Empties the field after a pick. For pickers that add to a list. */
		clearOnPick?: boolean;
		placeholder?: string;
		class?: string;
	};
	let {
		label,
		hideLabel = false,
		value = $bindable(null),
		search,
		create,
		onpick,
		clearOnPick = false,
		placeholder,
		class: className
	}: Props = $props();

	const id = $props.id();
	// The field shows the name of the picked item until the user types.
	let text = $derived(value?.name ?? '');
	let open = $state(false);
	let options = $state<T[]>([]);
	let active = $state(0);
	let run = 0;
	let timer: ReturnType<typeof setTimeout> | undefined;

	const typed = $derived(text.trim());
	const canCreate = $derived(
		!!create && typed !== '' && !options.some((o) => o.name.toLowerCase() === typed.toLowerCase())
	);
	const count = $derived(options.length + (canCreate ? 1 : 0));

	async function load() {
		const mine = ++run;
		const found = await search(typed);
		if (mine !== run) return;
		options = found;
		active = 0;
	}

	function show() {
		open = true;
		clearTimeout(timer);
		timer = setTimeout(() => void load(), 150);
	}

	function pick(option: T | null) {
		value = clearOnPick ? null : option;
		text = clearOnPick ? '' : (option?.name ?? '');
		open = false;
		onpick?.(option);
	}

	async function choose(index: number) {
		if (index < options.length) return pick(options[index]);
		if (!create || !canCreate) return;
		const made = await create(typed);
		if (made) pick(made);
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			if (!open) return show();
			if (count > 0) active = (active + (e.key === 'ArrowDown' ? 1 : count - 1)) % count;
		} else if (e.key === 'Enter' && open && count > 0) {
			// Keeps Enter from sending the form that the picker is in.
			e.preventDefault();
			void choose(active);
		} else if (e.key === 'Escape' && open) {
			e.preventDefault();
			open = false;
		}
	}

	// Leaving the field keeps the picked item, or clears it when the text is empty.
	function onfocusout(e: FocusEvent) {
		if (e.relatedTarget instanceof Node && e.currentTarget instanceof Node) {
			if (e.currentTarget.contains(e.relatedTarget)) return;
		}
		open = false;
		if (typed === '') {
			if (value) pick(null);
			return;
		}
		const same = options.find((o) => o.name.toLowerCase() === typed.toLowerCase());
		if (same && same.id !== value?.id) pick(same);
		else text = clearOnPick ? '' : (value?.name ?? '');
	}
</script>

<div class={cn('relative grid gap-1.5', className)} {onfocusout}>
	<label for={id} class={cn('text-sm font-medium', hideLabel && 'sr-only')}>{label}</label>
	<input
		{id}
		type="text"
		role="combobox"
		autocomplete="off"
		aria-autocomplete="list"
		aria-expanded={open}
		aria-controls="{id}-list"
		aria-activedescendant={open && count > 0 ? `${id}-${active}` : undefined}
		{placeholder}
		bind:value={text}
		oninput={show}
		onclick={show}
		{onkeydown}
		class="h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm shadow-xs outline-none placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring"
	/>
	{#if open}
		<ul
			id="{id}-list"
			role="listbox"
			aria-label={label}
			class="absolute top-full right-0 left-0 z-20 mt-1 max-h-60 min-w-48 overflow-auto rounded-md border bg-popover p-1 text-sm text-popover-foreground shadow-md"
		>
			{#each options as option, i (option.id)}
				<!-- The input handles the keys. A press on an option must not move the focus. -->
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li
					id="{id}-{i}"
					role="option"
					aria-selected={i === active}
					class={cn('cursor-pointer rounded-sm px-2 py-1.5', i === active && 'bg-accent')}
					onmousedown={(e) => e.preventDefault()}
					onclick={() => choose(i)}
					onmousemove={() => (active = i)}
				>
					{option.name}
				</li>
			{/each}
			{#if canCreate}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li
					id="{id}-{options.length}"
					role="option"
					aria-selected={active === options.length}
					class={cn(
						'cursor-pointer rounded-sm px-2 py-1.5',
						active === options.length && 'bg-accent'
					)}
					onmousedown={(e) => e.preventDefault()}
					onclick={() => choose(options.length)}
					onmousemove={() => (active = options.length)}
				>
					{m.picker_create({ name: typed })}
				</li>
			{:else if options.length === 0}
				<li class="px-2 py-1.5 text-muted-foreground">{m.picker_no_matches()}</li>
			{/if}
		</ul>
	{/if}
</div>
