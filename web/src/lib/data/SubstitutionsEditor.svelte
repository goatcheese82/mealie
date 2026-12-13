<script lang="ts">
	import Trash from '@lucide/svelte/icons/trash-2';
	import Button from '#lib/components/ui/button.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Picker from '#lib/components/ui/picker.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { searchFoods } from '#lib/recipes/lookups.js';
	import { cn } from '#lib/utils.js';
	import { blankSubstitution, type SubstitutionDraft } from './substitutions.js';

	type Props = {
		substitutions: SubstitutionDraft[];
		/** Says where the substitutions hold: in every recipe or in one. */
		hint: string;
		/** The food that the substitutions are for. It cannot replace itself. */
		except?: string;
		class?: string;
	};
	let { substitutions = $bindable(), hint, except, class: className }: Props = $props();

	// Leaves out the food itself and the foods that other rows have.
	function search(row: SubstitutionDraft) {
		return async (q: string) => {
			const taken = new Set(substitutions.flatMap((s) => (s.food && s !== row ? [s.food.id] : [])));
			const found = await searchFoods(q);
			return found
				.filter((f) => f.id !== except && !taken.has(f.id))
				.map((f) => ({ id: f.id, name: f.name }));
		};
	}
</script>

<fieldset class={cn('grid gap-2', className)}>
	<legend class="text-sm font-medium">{m.substitutions()}</legend>
	<p class="text-xs text-muted-foreground">{hint}</p>
	{#if substitutions.length > 0}
		<ol class="grid gap-2">
			{#each substitutions as sub, i (sub.key)}
				<li>
					<fieldset class="grid grid-cols-[1fr_auto] items-end gap-2 sm:grid-cols-[12rem_1fr_auto]">
						<legend class="sr-only">{m.substitution_n({ n: i + 1 })}</legend>
						<Picker
							label={m.substitution_food()}
							class="col-span-2 sm:col-span-1"
							bind:value={sub.food}
							search={search(sub)}
						/>
						<Field
							label={m.substitution_note()}
							placeholder={m.substitution_note_placeholder()}
							bind:value={sub.note}
							maxlength={512}
						/>
						<Button
							variant="ghost"
							size="icon"
							aria-label={m.substitution_remove({ n: i + 1 })}
							onclick={() => (substitutions = substitutions.filter((s) => s.key !== sub.key))}
						>
							<Trash class="size-4" aria-hidden="true" />
						</Button>
					</fieldset>
				</li>
			{/each}
		</ol>
	{/if}
	<Button
		variant="outline"
		size="sm"
		class="justify-self-start"
		onclick={() => (substitutions = [...substitutions, blankSubstitution()])}
	>
		{m.substitution_add()}
	</Button>
</fieldset>
