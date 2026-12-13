<script lang="ts">
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import Trash from '@lucide/svelte/icons/trash-2';
	import Button from '#lib/components/ui/button.svelte';
	import { m } from '#lib/paraglide/messages.js';

	type Props = {
		/** What the row is, for the button names: "Ingredient 2". */
		name: string;
		first: boolean;
		last: boolean;
		onmove: (by: number) => void;
		onremove: () => void;
	};
	let { name, first, last, onmove, onremove }: Props = $props();
</script>

<div class="flex gap-1">
	<Button
		variant="ghost"
		size="icon"
		disabled={first}
		aria-label={m.recipe_move_up({ name })}
		onclick={() => onmove(-1)}
	>
		<ArrowUp class="size-4" aria-hidden="true" />
	</Button>
	<Button
		variant="ghost"
		size="icon"
		disabled={last}
		aria-label={m.recipe_move_down({ name })}
		onclick={() => onmove(1)}
	>
		<ArrowDown class="size-4" aria-hidden="true" />
	</Button>
	<Button variant="ghost" size="icon" aria-label={m.recipe_remove({ name })} onclick={onremove}>
		<Trash class="size-4" aria-hidden="true" />
	</Button>
</div>
