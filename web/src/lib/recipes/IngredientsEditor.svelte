<script lang="ts">
	import Button from '#lib/components/ui/button.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Picker from '#lib/components/ui/picker.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { substitutionList } from '#lib/data/substitutions.js';
	import SubstitutionsEditor from '#lib/data/SubstitutionsEditor.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { blankIngredient, splitLines, type IngredientDraft, type Option } from './draft.js';
	import { createFood, createUnit, searchFoods, searchUnits } from './lookups.js';
	import { moved } from './move.js';
	import { parseQuantity } from './quantity.js';
	import RowTools from './RowTools.svelte';

	type Props = {
		ingredients: IngredientDraft[];
		/** True when the user can add units and foods. */
		canCreate: boolean;
		searchRecipes: (q: string) => Promise<Option[]>;
	};
	let { ingredients = $bindable(), canCreate, searchRecipes }: Props = $props();

	let pasting = $state(false);
	let pasted = $state('');
	// Rows that show the fields few lines need: a heading, a recipe and substitutions.
	let expanded = $state<Record<string, boolean>>({});

	function addPasted() {
		ingredients = [...ingredients, ...splitLines(pasted).map((line) => blankIngredient(line))];
		pasted = '';
		pasting = false;
	}
</script>

<ol class="grid gap-3">
	{#each ingredients as ing, i (ing.key)}
		{@const name = m.recipe_ingredient_n({ n: i + 1 })}
		{@const more = expanded[ing.key] || !!ing.title || !!ing.recipe || ing.substitutions.length > 0}
		<li>
			<fieldset class="grid gap-2 rounded-lg border p-3">
				<legend class="sr-only">{name}</legend>
				{#if more}
					<div class="grid gap-2 sm:grid-cols-2">
						<Field
							label={m.recipe_section_title()}
							hint={m.recipe_section_title_hint()}
							bind:value={ing.title}
						/>
						<Picker
							label={m.recipe_ingredient_recipe()}
							bind:value={ing.recipe}
							search={searchRecipes}
						/>
					</div>
				{/if}
				<div class="grid grid-cols-[5rem_1fr] gap-2 sm:grid-cols-[5rem_9rem_1fr]">
					<Field
						label={m.recipe_quantity()}
						bind:value={ing.quantity}
						inputmode="decimal"
						aria-invalid={Number.isNaN(parseQuantity(ing.quantity))}
					/>
					<Picker
						label={m.recipe_unit()}
						bind:value={ing.unit}
						search={searchUnits}
						create={canCreate ? createUnit : undefined}
					/>
					<Picker
						label={m.recipe_food()}
						class="col-span-2 sm:col-span-1"
						bind:value={ing.food}
						search={searchFoods}
						create={canCreate ? createFood : undefined}
					/>
				</div>
				<div class="flex flex-wrap items-end gap-2">
					<Field label={m.recipe_note()} bind:value={ing.note} class="min-w-40 flex-1" />
					{#if !more}
						<Button
							variant="outline"
							size="sm"
							class="h-9"
							onclick={() => (expanded[ing.key] = true)}
							aria-label={m.recipe_more_named({ name })}
						>
							{m.recipe_more()}
						</Button>
					{/if}
					<RowTools
						{name}
						first={i === 0}
						last={i === ingredients.length - 1}
						onmove={(by: number) => (ingredients = moved(ingredients, i, by))}
						onremove={() => (ingredients = ingredients.filter((x) => x.key !== ing.key))}
					/>
				</div>
				{#if more}
					<SubstitutionsEditor
						bind:substitutions={ing.substitutions}
						hint={m.substitutions_line_hint()}
						except={ing.food?.id}
					/>
					{#if ing.food && ing.food.substitutions.length > 0}
						<p class="text-xs text-muted-foreground">
							{m.substitution_from_food({
								food: ing.food.name,
								list: substitutionList(ing.food.substitutions)
							})}
						</p>
					{/if}
				{/if}
			</fieldset>
		</li>
	{/each}
</ol>

{#if pasting}
	<div class="mt-3 grid gap-2">
		<Textarea
			label={m.recipe_paste_ingredients()}
			hint={m.recipe_paste_ingredients_hint()}
			bind:value={pasted}
			rows={6}
		/>
		<div class="flex gap-2">
			<Button onclick={addPasted} disabled={!pasted.trim()}>{m.data_add()}</Button>
			<Button variant="outline" onclick={() => (pasting = false)}>{m.cancel()}</Button>
		</div>
	</div>
{:else}
	<div class="mt-3 flex flex-wrap gap-2">
		<Button variant="outline" onclick={() => (ingredients = [...ingredients, blankIngredient()])}>
			{m.recipe_add_ingredient()}
		</Button>
		<Button variant="outline" onclick={() => (pasting = true)}>{m.recipe_add_several()}</Button>
	</div>
{/if}
