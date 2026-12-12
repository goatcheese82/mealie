<script lang="ts">
	import Button from '#lib/components/ui/button.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { standardUnits, type StandardUnit, type UnitDraft } from './units.js';

	type Props = {
		draft: UnitDraft;
		submitLabel: string;
		onsubmit: () => void | Promise<void>;
		oncancel?: () => void;
	};
	let { draft = $bindable(), submitLabel, onsubmit, oncancel }: Props = $props();

	const standardNames: Record<StandardUnit, () => string> = {
		fluid_ounce: m.std_fluid_ounce,
		cup: m.std_cup,
		ounce: m.std_ounce,
		pound: m.std_pound,
		milliliter: m.std_milliliter,
		liter: m.std_liter,
		gram: m.std_gram,
		kilogram: m.std_kilogram
	};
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
	<Field label={m.data_abbreviation()} bind:value={draft.abbreviation} maxlength={32} />
	<Field
		label={m.data_plural_abbreviation()}
		bind:value={draft.pluralAbbreviation}
		maxlength={32}
	/>
	<Field
		class="sm:col-span-2"
		label={m.data_description_field()}
		bind:value={draft.description}
		maxlength={1024}
	/>
	<Field
		class="sm:col-span-2"
		label={m.data_aliases()}
		hint={m.data_aliases_hint()}
		bind:value={draft.aliases}
	/>
	<Field
		label={m.data_standard_quantity()}
		hint={m.data_standard_hint()}
		type="number"
		min={0}
		step="any"
		bind:value={draft.standardQuantity}
	/>
	<Select label={m.data_standard_unit()} bind:value={draft.standardUnit}>
		<option value="">{m.data_none()}</option>
		{#each standardUnits as s (s)}
			<option value={s}>{standardNames[s]()}</option>
		{/each}
	</Select>
	<Checkbox label={m.data_use_abbreviation()} bind:checked={draft.useAbbreviation} />
	<Checkbox label={m.data_fraction()} bind:checked={draft.fraction} />
	<div class="flex gap-2 sm:col-span-2">
		<Button type="submit">{submitLabel}</Button>
		{#if oncancel}
			<Button variant="outline" onclick={oncancel}>{m.cancel()}</Button>
		{/if}
	</div>
</form>
