<script lang="ts">
	import Button from '#lib/components/ui/button.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { FoodDraft, Label } from './foods.js';
	import SubstitutionsEditor from './SubstitutionsEditor.svelte';

	type Props = {
		draft: FoodDraft;
		labels: Label[];
		/** The id of the food that is edited. A new food has none. */
		foodId?: string;
		submitLabel: string;
		onsubmit: () => void | Promise<void>;
		oncancel?: () => void;
	};
	let { draft = $bindable(), labels, foodId, submitLabel, onsubmit, oncancel }: Props = $props();
</script>

<form
	class="grid gap-4 sm:grid-cols-2"
	onsubmit={(e) => {
		e.preventDefault();
		void onsubmit();
	}}
>
	<Field label={m.data_name()} bind:value={draft.name} maxlength={128} required />
	<Field label={m.data_plural_name()} bind:value={draft.pluralName} maxlength={128} />
	<Select label={m.data_label()} bind:value={draft.labelId}>
		<option value="">{m.data_none()}</option>
		{#each labels as l (l.id)}
			<option value={l.id}>{l.name}</option>
		{/each}
	</Select>
	<Field label={m.data_description_field()} bind:value={draft.description} maxlength={1024} />
	<Field
		class="sm:col-span-2"
		label={m.data_aliases()}
		hint={m.data_aliases_hint()}
		bind:value={draft.aliases}
	/>
	<SubstitutionsEditor
		class="sm:col-span-2"
		bind:substitutions={draft.substitutions}
		hint={m.substitutions_food_hint()}
		except={foodId}
	/>
	<div class="flex gap-2 sm:col-span-2">
		<Button type="submit">{submitLabel}</Button>
		{#if oncancel}
			<Button variant="outline" onclick={oncancel}>{m.cancel()}</Button>
		{/if}
	</div>
</form>
