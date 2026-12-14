<script lang="ts">
	import { untrack } from 'svelte';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Picker from '#lib/components/ui/picker.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { Option } from '#lib/recipes/draft.js';
	import { searchFoods, searchUnits } from '#lib/recipes/lookups.js';
	import { parseQuantity, quantityInput } from '#lib/recipes/quantity.js';
	import { itemBody, itemText, type ItemBody, type ListLabel, type ShoppingItem } from './items.js';

	type Props = {
		item: ShoppingItem;
		/** The labels of the group, in the order of the list. */
		labels: ListLabel[];
		/** True when the item can go up or down in its group. */
		canUp: boolean;
		canDown: boolean;
		/** Saves the item. The answer is a problem to show, or nothing. */
		onsave: (body: ItemBody & { checked: boolean }) => Promise<string | undefined>;
		onmove: (by: number) => void;
		onremove: () => void;
		oncancel: () => void;
	};
	let { item, labels, canUp, canDown, onsave, onmove, onremove, oncancel }: Props = $props();

	// The form starts with the item and then has its own state: a new load of
	// the list must not remove text that the person did not save yet.
	const first = untrack(() => item);
	let amount = $state(quantityInput(first.quantity));
	let unit = $state<Option | null>(
		first.unit ? { id: first.unit.id, name: first.unit.name } : null
	);
	let food = $state<Option | null>(
		first.food ? { id: first.food.id, name: first.food.name } : null
	);
	let note = $state(first.note);
	let labelId = $state(first.ownLabelId ?? '');
	let busy = $state(false);
	let error = $state('');
	const name = $derived(itemText(item));

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		const quantity = parseQuantity(amount) ?? 0;
		if (!food && note.trim() === '') error = m.shopping_item_error_content();
		else if (!(quantity >= 0)) error = m.shopping_item_error_amount();
		else error = '';
		if (error) return;
		busy = true;
		const problem = await onsave(
			itemBody(item, {
				quantity,
				unitId: unit?.id,
				foodId: food?.id,
				note: note.trim(),
				labelId: labelId || undefined
			})
		);
		busy = false;
		error = problem ?? '';
	}
</script>

<form class="grid gap-3 rounded-lg border bg-muted/30 p-3" onsubmit={save} novalidate>
	<div class="grid items-start gap-3 sm:grid-cols-2">
		<Field
			label={m.recipe_quantity()}
			hint={m.shopping_item_amount_hint()}
			bind:value={amount}
			inputmode="decimal"
			autocomplete="off"
		/>
		<Picker label={m.recipe_unit()} bind:value={unit} search={searchUnits} />
		<Picker label={m.recipe_food()} bind:value={food} search={searchFoods} />
		<Select label={m.data_label()} bind:value={labelId}>
			<option value="">{food ? m.shopping_item_label_of_food() : m.shopping_no_label()}</option>
			{#each labels as label (label.id)}
				<option value={label.id}>{label.name}</option>
			{/each}
		</Select>
	</div>
	<Field label={m.recipe_note()} bind:value={note} maxlength={1000} />

	{#if error}<Alert tone="error">{error}</Alert>{/if}

	<div class="flex flex-wrap items-center gap-2">
		<Button type="submit" disabled={busy}>{m.data_save()}</Button>
		<Button variant="outline" onclick={oncancel}>{m.cancel()}</Button>
		<Button
			variant="outline"
			disabled={!canUp}
			aria-label={m.recipe_move_up({ name })}
			onclick={() => onmove(-1)}
		>
			{m.shopping_item_up()}
		</Button>
		<Button
			variant="outline"
			disabled={!canDown}
			aria-label={m.recipe_move_down({ name })}
			onclick={() => onmove(1)}
		>
			{m.shopping_item_down()}
		</Button>
		<Button variant="destructive" class="sm:ml-auto" onclick={onremove}>
			{m.shopping_item_remove()}
		</Button>
	</div>
</form>
