<script lang="ts">
	import type { User } from '#lib/auth/session.svelte.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import MultiPicker from '#lib/components/ui/multi-picker.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { canOrganize } from '#lib/data/permissions.js';
	import { m } from '#lib/paraglide/messages.js';
	import AssetsEditor from './AssetsEditor.svelte';
	import { blankNote, invalidField, NUTRIENTS, type Recipe, type RecipeDraft } from './draft.js';
	import ImageField from './ImageField.svelte';
	import IngredientsEditor from './IngredientsEditor.svelte';
	import {
		createCategory,
		createTag,
		createTool,
		searchCategories,
		searchRecipes,
		searchTags,
		searchTools
	} from './lookups.js';
	import type { ImageChange } from './media.js';
	import { moved } from './move.js';
	import { nutrientLabel } from './nutrition.js';
	import RowTools from './RowTools.svelte';
	import StepsEditor from './StepsEditor.svelte';

	type Props = {
		draft: RecipeDraft;
		/** What to do to the image on save. The page does it after it saves the recipe. */
		image: ImageChange;
		user: User;
		/** The saved recipe, when this is an edit. */
		saved?: Recipe;
		/** An error from the last save. */
		error?: string;
		onsave: () => Promise<void>;
		oncancel: () => void;
		/** Reads the ingredient lines that are only text when the editor opens. */
		parseIngredients?: boolean;
	};
	let {
		draft = $bindable(),
		image = $bindable(),
		user,
		saved,
		error = '',
		onsave,
		oncancel,
		parseIngredients = false
	}: Props = $props();

	// Files are attached and removed at once, so they are not in the draft.
	// svelte-ignore state_referenced_locally
	let assets = $state(saved?.assets ?? []);

	const organizer = $derived(canOrganize(user));
	// Only the owner and admins can lock and unlock.
	const canLock = $derived(!saved || user.permissions.admin || saved.ownerId === user.id);
	const findRecipes = $derived(searchRecipes(saved?.id));

	let busy = $state(false);
	let problem = $state('');
	const problems = {
		name: m.recipe_error_name,
		servings: m.recipe_error_number,
		yield: m.recipe_error_number,
		quantity: m.recipe_error_quantity
	};

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		const field = invalidField(draft);
		problem = field ? problems[field]() : '';
		if (field) return;
		busy = true;
		await onsave();
		busy = false;
	}
</script>

<form class="grid gap-6" onsubmit={submit} novalidate>
	<Card title={m.recipe_about()}>
		<div class="grid gap-4">
			<Field label={m.data_name()} bind:value={draft.name} required maxlength={256} />
			<Textarea label={m.data_description_field()} bind:value={draft.description} rows={3} />
			<div class="grid gap-4 sm:grid-cols-3">
				<Field
					label={m.recipe_prep_time()}
					bind:value={draft.prepTime}
					maxlength={64}
					placeholder={m.recipe_time_placeholder()}
				/>
				<Field label={m.recipe_cook_time()} bind:value={draft.performTime} maxlength={64} />
				<Field label={m.recipe_total_time()} bind:value={draft.totalTime} maxlength={64} />
			</div>
			<div class="grid gap-4 sm:grid-cols-3">
				<Field label={m.recipe_servings()} bind:value={draft.servings} inputmode="decimal" />
				<Field
					label={m.recipe_yield_quantity()}
					bind:value={draft.yieldQuantity}
					inputmode="decimal"
				/>
				<Field
					label={m.recipe_yield_text()}
					bind:value={draft.yieldText}
					maxlength={128}
					placeholder={m.recipe_yield_placeholder()}
				/>
			</div>
			<Field
				label={m.recipe_source()}
				type="url"
				bind:value={draft.sourceUrl}
				maxlength={2048}
				placeholder="https://"
			/>
			<div class="grid gap-4 sm:grid-cols-3">
				<MultiPicker
					label={m.data_tags()}
					bind:values={draft.tags}
					search={searchTags}
					create={organizer ? createTag : undefined}
				/>
				<MultiPicker
					label={m.data_categories()}
					bind:values={draft.categories}
					search={searchCategories}
					create={organizer ? createCategory : undefined}
				/>
				<MultiPicker
					label={m.data_tools()}
					bind:values={draft.tools}
					search={searchTools}
					create={organizer ? createTool : undefined}
				/>
			</div>
		</div>
	</Card>

	<Card title={m.recipe_image()}>
		<ImageField current={saved?.image?.medium} bind:change={image} />
	</Card>

	<Card title={m.recipe_ingredients()}>
		<IngredientsEditor
			bind:ingredients={draft.ingredients}
			canCreate={organizer}
			searchRecipes={findRecipes}
			autoParse={parseIngredients}
		/>
	</Card>

	<Card title={m.recipe_instructions()} description={m.recipe_markdown_hint()}>
		<StepsEditor bind:steps={draft.steps} ingredients={draft.ingredients} />
	</Card>

	<Card title={m.recipe_notes()}>
		<ol class="grid gap-3">
			{#each draft.notes as note, i (note.key)}
				{@const name = m.recipe_note_n({ n: i + 1 })}
				<li class="grid gap-2 rounded-lg border p-3">
					<div class="flex flex-wrap items-end gap-2">
						<Field label={m.recipe_note_title()} bind:value={note.title} class="min-w-40 flex-1" />
						<RowTools
							{name}
							first={i === 0}
							last={i === draft.notes.length - 1}
							onmove={(by: number) => (draft.notes = moved(draft.notes, i, by))}
							onremove={() => (draft.notes = draft.notes.filter((x) => x.key !== note.key))}
						/>
					</div>
					<Textarea label={m.recipe_note_text({ n: i + 1 })} hideLabel bind:value={note.text} />
				</li>
			{/each}
		</ol>
		<Button
			variant="outline"
			class="mt-3"
			onclick={() => (draft.notes = [...draft.notes, blankNote()])}
		>
			{m.recipe_add_note()}
		</Button>
	</Card>

	<Card title={m.recipe_nutrition()} description={m.recipe_nutrition_hint()}>
		<div class="grid grid-cols-2 gap-4 sm:grid-cols-3">
			{#each NUTRIENTS as nutrient (nutrient)}
				<Field
					label={nutrientLabel(nutrient)}
					bind:value={draft.nutrition[nutrient]}
					maxlength={64}
				/>
			{/each}
		</div>
	</Card>

	<Card title={m.recipe_files()} description={m.recipe_files_hint()}>
		{#if saved}
			<div class="grid gap-4">
				<AssetsEditor
					recipeId={saved.id}
					bind:assets
					onattach={() => (draft.settings.showAssets = true)}
				/>
				<Checkbox label={m.recipe_setting_show_assets()} bind:checked={draft.settings.showAssets} />
			</div>
		{:else}
			<p class="text-sm text-muted-foreground">{m.recipe_files_new_hint()}</p>
		{/if}
	</Card>

	<Card title={m.recipe_settings()}>
		<div class="grid gap-3">
			<Checkbox
				label={m.recipe_setting_show_nutrition()}
				bind:checked={draft.settings.showNutrition}
			/>
			<Checkbox label={m.recipe_setting_public()} bind:checked={draft.settings.public} />
			<Checkbox
				label={m.recipe_setting_locked()}
				bind:checked={draft.settings.locked}
				disabled={!canLock}
			/>
		</div>
	</Card>

	{#if problem || error}
		<Alert tone="error">{problem || error}</Alert>
	{/if}
	<div class="flex gap-2">
		<Button type="submit" disabled={busy}>{m.data_save()}</Button>
		<Button variant="outline" onclick={oncancel}>{m.cancel()}</Button>
	</div>
</form>
