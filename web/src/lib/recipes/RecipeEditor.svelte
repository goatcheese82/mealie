<script lang="ts">
	import { beforeNavigate } from '$app/navigation';
	import { tick } from 'svelte';
	import type { User } from '#lib/auth/session.svelte.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import CardDetails from '#lib/components/ui/card-details.svelte';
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

	// The form as it was when the editor opened, to see if there is a change.
	const start = JSON.stringify(draft);
	const changed = $derived(JSON.stringify(draft) !== start || !!image.file || image.remove);

	// A person who leaves with changes that are not saved must say so first. A
	// save goes to the recipe page by itself, and the browser asks when a
	// person closes the tab.
	beforeNavigate((navigation) => {
		if (busy || !changed) return;
		if (navigation.type === 'leave' || !confirm(m.recipe_leave_confirm())) navigation.cancel();
	});

	const filledNutrients = $derived(NUTRIENTS.filter((n) => draft.nutrition[n].trim()).length);
	// The cards that few recipes use are open only when they hold something.
	// svelte-ignore state_referenced_locally
	let nutritionOpen = $state(filledNutrients > 0);
	// svelte-ignore state_referenced_locally
	let filesOpen = $state(assets.length > 0);

	const sections = [
		{ id: 'about', label: m.recipe_about },
		{ id: 'image', label: m.recipe_image },
		{ id: 'ingredients', label: m.recipe_ingredients },
		{ id: 'instructions', label: m.recipe_instructions },
		{ id: 'notes', label: m.recipe_notes },
		{ id: 'nutrition', label: m.recipe_nutrition },
		{ id: 'files', label: m.recipe_files },
		{ id: 'settings', label: m.recipe_settings }
	] as const;
	const uid = $props.id();

	/** Shows a part of the form, and opens it when it is closed. */
	async function show(id: (typeof sections)[number]['id']) {
		if (id === 'nutrition') nutritionOpen = true;
		if (id === 'files') filesOpen = true;
		// The card has its open height before the page moves to it.
		await tick();
		const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
		document
			.getElementById(`${uid}-${id}`)
			?.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: 'start' });
	}

	// Below the row of the section buttons, which stays at the top.
	const part = 'scroll-mt-16';
</script>

<form class="grid gap-6" onsubmit={submit} novalidate>
	<!-- The negative margins take the row to the edges of the page on a phone. -->
	<nav
		aria-label={m.recipe_sections()}
		class="sticky top-0 z-10 -mx-4 -my-2 overflow-x-auto bg-background/95 px-4 py-2 backdrop-blur sm:-mx-6 sm:px-6"
	>
		<ul class="flex w-max gap-1.5">
			{#each sections as section (section.id)}
				<li>
					<button
						type="button"
						onclick={() => show(section.id)}
						class="h-9 rounded-full border border-input bg-card px-3.5 text-sm font-medium whitespace-nowrap outline-none hover:bg-accent hover:text-accent-foreground focus-visible:ring-2 focus-visible:ring-ring"
					>
						{section.label()}
					</button>
				</li>
			{/each}
		</ul>
	</nav>

	<Card title={m.recipe_about()} id="{uid}-about" class={part}>
		<div class="grid gap-4">
			<Field label={m.data_name()} bind:value={draft.name} required maxlength={256} />
			<Textarea label={m.data_description_field()} bind:value={draft.description} rows={3} grow />
			<div class="grid grid-cols-3 gap-3 sm:gap-4">
				<Field
					label={m.recipe_prep_time()}
					bind:value={draft.prepTime}
					maxlength={64}
					placeholder={m.recipe_time_placeholder()}
				/>
				<Field label={m.recipe_cook_time()} bind:value={draft.performTime} maxlength={64} />
				<Field label={m.recipe_total_time()} bind:value={draft.totalTime} maxlength={64} />
			</div>
			<div class="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4">
				<Field label={m.recipe_servings()} bind:value={draft.servings} inputmode="decimal" />
				<Field
					label={m.recipe_yield_quantity()}
					bind:value={draft.yieldQuantity}
					inputmode="decimal"
				/>
				<Field
					label={m.recipe_yield_text()}
					class="col-span-2 sm:col-span-1"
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

	<Card title={m.recipe_image()} id="{uid}-image" class={part}>
		<ImageField current={saved?.image?.medium} bind:change={image} />
	</Card>

	<Card title={m.recipe_ingredients()} id="{uid}-ingredients" class={part}>
		<IngredientsEditor
			bind:ingredients={draft.ingredients}
			canCreate={organizer}
			searchRecipes={findRecipes}
			autoParse={parseIngredients}
		/>
	</Card>

	<Card
		title={m.recipe_instructions()}
		description={m.recipe_markdown_hint()}
		id="{uid}-instructions"
		class={part}
	>
		<StepsEditor bind:steps={draft.steps} ingredients={draft.ingredients} />
	</Card>

	<Card title={m.recipe_notes()} id="{uid}-notes" class={part}>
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
					<Textarea
						label={m.recipe_note_text({ n: i + 1 })}
						hideLabel
						grow
						bind:value={note.text}
					/>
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

	<CardDetails
		title={m.recipe_nutrition()}
		description={m.recipe_nutrition_hint()}
		status={filledNutrients > 0
			? m.recipe_nutrition_filled({ count: filledNutrients })
			: m.recipe_part_empty()}
		bind:open={nutritionOpen}
		id="{uid}-nutrition"
		class={part}
	>
		<div class="grid grid-cols-2 gap-4 sm:grid-cols-3">
			{#each NUTRIENTS as nutrient (nutrient)}
				<Field
					label={nutrientLabel(nutrient)}
					bind:value={draft.nutrition[nutrient]}
					maxlength={64}
				/>
			{/each}
		</div>
	</CardDetails>

	<CardDetails
		title={m.recipe_files()}
		description={m.recipe_files_hint()}
		status={assets.length > 0
			? m.recipe_files_attached({ count: assets.length })
			: m.recipe_part_empty()}
		bind:open={filesOpen}
		id="{uid}-files"
		class={part}
	>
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
	</CardDetails>

	<Card title={m.recipe_settings()} id="{uid}-settings" class={part}>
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

	<!-- Save stays at the bottom of the screen, so it is in reach from every part. -->
	<div
		class="sticky bottom-0 z-10 -mx-4 -mb-4 grid gap-2 border-t bg-background/95 px-4 pt-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] backdrop-blur sm:-mx-6 sm:-mb-6 sm:px-6"
	>
		{#if problem || error}
			<Alert tone="error">{problem || error}</Alert>
		{/if}
		<div class="flex flex-wrap items-center gap-2">
			<Button type="submit" disabled={busy}>{m.data_save()}</Button>
			<Button variant="outline" onclick={oncancel}>{m.cancel()}</Button>
			{#if changed}
				<p class="ml-1 text-sm text-muted-foreground">{m.recipe_unsaved()}</p>
			{/if}
		</div>
	</div>
</form>
