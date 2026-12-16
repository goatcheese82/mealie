<script lang="ts">
	import Button from '#lib/components/ui/button.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import {
		blankStep,
		emptyIngredient,
		splitLines,
		type IngredientDraft,
		type StepDraft
	} from './draft.js';
	import { ingredientText } from './ingredient-text.js';
	import { moved } from './move.js';
	import { parseQuantity } from './quantity.js';
	import RowTools from './RowTools.svelte';

	type Props = { steps: StepDraft[]; ingredients: IngredientDraft[] };
	let { steps = $bindable(), ingredients }: Props = $props();

	let pasting = $state(false);
	let pasted = $state('');

	// The ingredients a step can link to, with the text the recipe page shows.
	const linkable = $derived(
		ingredients
			.filter((i) => !emptyIngredient(i))
			.map((i) => ({
				key: i.key,
				text: ingredientText({
					quantity: parseQuantity(i.quantity) || undefined,
					unit: i.unit,
					food: i.food,
					note: i.note,
					recipe: i.recipe
				})
			}))
	);

	function toggle(step: StepDraft, key: string, on: boolean) {
		step.ingredientKeys = on
			? [...step.ingredientKeys, key]
			: step.ingredientKeys.filter((k) => k !== key);
	}

	function addPasted() {
		steps = [...steps, ...splitLines(pasted).map((line) => blankStep(line))];
		pasted = '';
		pasting = false;
	}
</script>

<ol class="grid gap-3">
	{#each steps as step, i (step.key)}
		{@const name = m.recipe_step_n({ n: i + 1 })}
		<li class="grid gap-2 rounded-lg border p-3">
			<div class="flex flex-wrap items-end gap-2">
				<span class="mr-auto pb-2 text-sm font-semibold">{name}</span>
				<RowTools
					{name}
					first={i === 0}
					last={i === steps.length - 1}
					onmove={(by: number) => (steps = moved(steps, i, by))}
					onremove={() => (steps = steps.filter((x) => x.key !== step.key))}
				/>
			</div>
			<Textarea
				label={m.recipe_step_text({ n: i + 1 })}
				hideLabel
				grow
				bind:value={step.text}
				rows={3}
			/>
			<details class="text-sm" open={!!step.title || step.ingredientKeys.length > 0}>
				<summary class="cursor-pointer text-muted-foreground">{m.recipe_step_more()}</summary>
				<div class="mt-2 grid gap-3">
					<Field
						label={m.recipe_section_title()}
						hint={m.recipe_section_title_hint()}
						bind:value={step.title}
					/>
					{#if linkable.length > 0}
						<fieldset class="grid gap-1.5">
							<legend class="mb-1.5 text-sm font-medium">{m.recipe_step_ingredients()}</legend>
							{#each linkable as ing (ing.key)}
								<label class="flex items-center gap-2">
									<input
										type="checkbox"
										class="size-4 accent-primary"
										checked={step.ingredientKeys.includes(ing.key)}
										onchange={(e) => toggle(step, ing.key, e.currentTarget.checked)}
									/>
									{ing.text}
								</label>
							{/each}
						</fieldset>
					{/if}
				</div>
			</details>
		</li>
	{/each}
</ol>

{#if pasting}
	<div class="mt-3 grid gap-2">
		<Textarea
			label={m.recipe_paste_steps()}
			hint={m.recipe_paste_steps_hint()}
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
		<Button variant="outline" onclick={() => (steps = [...steps, blankStep()])}>
			{m.recipe_add_step()}
		</Button>
		<Button variant="outline" onclick={() => (pasting = true)}>{m.recipe_add_several()}</Button>
	</div>
{/if}
