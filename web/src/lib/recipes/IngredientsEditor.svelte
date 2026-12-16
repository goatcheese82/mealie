<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Picker from '#lib/components/ui/picker.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { substitutionList } from '#lib/data/substitutions.js';
	import SubstitutionsEditor from '#lib/data/SubstitutionsEditor.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import {
		blankIngredient,
		splitLines,
		type IngredientDraft,
		type IngredientFood,
		type IngredientUnit,
		type Option
	} from './draft.js';
	import { loadImportOptions } from './import-options.js';
	import { createFood, createUnit, searchFoods, searchUnits } from './lookups.js';
	import { moved } from './move.js';
	import {
		applyParsed,
		fillMissing,
		isTextOnly,
		missingFood,
		missingUnit,
		type ParsedRow
	} from './parse.js';
	import { parseQuantity } from './quantity.js';
	import RowTools from './RowTools.svelte';

	type Props = {
		ingredients: IngredientDraft[];
		/** True when the user can add units and foods. */
		canCreate: boolean;
		searchRecipes: (q: string) => Promise<Option[]>;
		/** Reads the lines that are only text when the editor opens. */
		autoParse?: boolean;
	};
	let { ingredients = $bindable(), canCreate, searchRecipes, autoParse = false }: Props = $props();

	let pasting = $state(false);
	let pasted = $state('');
	// Rows that show the fields few lines need: a heading, a recipe and substitutions.
	let expanded = $state<Record<string, boolean>>({});

	function addPasted() {
		ingredients = [...ingredients, ...splitLines(pasted).map((line) => blankIngredient(line))];
		pasted = '';
		pasting = false;
	}

	// The lines that the server read, by the key of the line. A line stays
	// here until the cook saves or puts the text back.
	let parsed = $state<Record<string, ParsedRow>>({});
	let parsing = $state(false);
	let parseError = $state('');
	// A unit or a food that the server did not make, by the key of the line.
	let addError = $state<Record<string, string>>({});
	let status = $state<HTMLElement>();
	let rows = $state<HTMLElement>();

	/** Puts a new line after the line `after` and moves the focus to its amount. */
	async function addAfter(after: number) {
		ingredients = [
			...ingredients.slice(0, after + 1),
			blankIngredient(),
			...ingredients.slice(after + 1)
		];
		await tick();
		rows?.querySelector<HTMLInputElement>(`:scope > li:nth-child(${after + 2}) input`)?.focus();
	}

	// In a form, Enter saves the recipe. In a line it makes the next line.
	function onEnter(e: KeyboardEvent, i: number) {
		if (e.key !== 'Enter' || e.isComposing) return;
		e.preventDefault();
		void addAfter(i);
	}

	const canParse = $derived(ingredients.some(isTextOnly));
	const parsedCount = $derived(ingredients.filter((i) => parsed[i.key]).length);

	// True when the server has an AI model that can read the lines.
	let hasAI = $state(false);

	async function parse(reader: 'nlp' | 'ai' = 'nlp') {
		const lines = ingredients.filter(isTextOnly);
		if (lines.length === 0 || parsing) return;
		parsing = true;
		parseError = '';
		const result = await api
			.POST('/api/v1/ingredients/parse', {
				body: { lines: lines.map((i) => i.note.trim()), reader }
			})
			.catch(() => undefined);
		parsing = false;
		const data = result?.data;
		if (!data || data.items.length !== lines.length) {
			// The server says why the model did not read the lines.
			parseError = problemMessage(result?.error, m.recipe_parse_failed());
			return;
		}
		const read = new Map(lines.map((line, n) => [line.key, data.items[n]]));
		ingredients = ingredients.map((ing) => {
			const item = read.get(ing.key);
			// The cook can change a line while the server reads it. Such a line stays as it is.
			if (!item || !isTextOnly(ing) || ing.note.trim() !== item.input) return ing;
			const next = applyParsed(ing, item);
			parsed[ing.key] = next.row;
			return next.ing;
		});
	}

	function unparse() {
		ingredients = ingredients.map((ing) => parsed[ing.key]?.before ?? ing);
		parsed = {};
		addError = {};
	}

	/** Sets the unit or the food of a line. A line that the server read gets its note in order. */
	function pick(i: number, made: { unit?: IngredientUnit | null; food?: IngredientFood | null }) {
		const ing = ingredients[i];
		const row = parsed[ing.key];
		const unit = made.unit ?? undefined;
		const food = made.food ?? undefined;
		if (row && ((unit && missingUnit(row.line)) || (food && missingFood(row.line)))) {
			const next = fillMissing(ing, row, { ...(unit && { unit }), ...(food && { food }) });
			ingredients[i] = next.ing;
			parsed[ing.key] = next.row;
		}
		if (made.unit !== undefined) ingredients[i].unit = made.unit;
		if (made.food !== undefined) ingredients[i].food = made.food;
	}

	async function addUnit(i: number, name: string, pluralName: string) {
		const key = ingredients[i].key;
		const unit = await createUnit(name, pluralName || undefined);
		const at = ingredients.findIndex((x) => x.key === key);
		if (at < 0) return;
		addError[key] = unit ? '' : m.recipe_parse_add_failed({ name });
		if (unit) pick(at, { unit });
	}

	async function addFood(i: number, name: string) {
		const key = ingredients[i].key;
		const food = await createFood(name);
		const at = ingredients.findIndex((x) => x.key === key);
		if (at < 0) return;
		addError[key] = food ? '' : m.recipe_parse_add_failed({ name });
		if (food) pick(at, { food });
	}

	onMount(async () => {
		void loadImportOptions().then((options) => (hasAI = options.aiPages));
		if (!autoParse || !canParse) return;
		await parse();
		await tick();
		status?.scrollIntoView({ block: 'center' });
	});
</script>

{#if canParse || parsing || parsedCount > 0 || parseError}
	<div class="mb-3 grid gap-2" bind:this={status}>
		{#if canParse || parsing}
			<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
				<Button variant="outline" onclick={() => parse()} disabled={parsing}>
					{m.recipe_parse()}
				</Button>
				{#if hasAI}
					<Button variant="outline" onclick={() => parse('ai')} disabled={parsing}>
						{m.recipe_parse_ai()}
					</Button>
				{/if}
				<p class="text-sm text-muted-foreground">
					{parsing ? m.recipe_parse_busy() : m.recipe_parse_hint()}
				</p>
			</div>
			{#if hasAI && !parsing}
				<p class="text-sm text-muted-foreground">{m.recipe_parse_ai_hint()}</p>
			{/if}
		{/if}
		{#if parseError}
			<Alert tone="error">{parseError}</Alert>
		{/if}
		{#if parsedCount > 0}
			<Alert>
				<span class="flex flex-wrap items-center gap-x-3 gap-y-1">
					{m.recipe_parse_done({ count: parsedCount })}
					<Button variant="outline" size="sm" onclick={unparse}>{m.recipe_parse_undo()}</Button>
				</span>
			</Alert>
		{/if}
	</div>
{/if}

<ol class="divide-y border-y" bind:this={rows}>
	{#each ingredients as ing, i (ing.key)}
		{@const name = m.recipe_ingredient_n({ n: i + 1 })}
		{@const more = expanded[ing.key] || !!ing.title || !!ing.recipe || ing.substitutions.length > 0}
		{@const row = parsed[ing.key]}
		<li class="py-3">
			<fieldset class="grid gap-2">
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
				<!--
					The words in the empty fields say what they are, so a line has no
					label rows. A wide screen has the whole line in one row.
				-->
				<div
					class="grid grid-cols-[4.25rem_6rem_minmax(0,1fr)] gap-2 lg:grid-cols-[4.5rem_8rem_minmax(0,1fr)_minmax(0,1.9fr)]"
				>
					<Field
						label={m.recipe_quantity()}
						hideLabel
						placeholder={m.recipe_quantity()}
						bind:value={ing.quantity}
						inputmode="decimal"
						aria-invalid={Number.isNaN(parseQuantity(ing.quantity))}
						onkeydown={(e: KeyboardEvent) => onEnter(e, i)}
					/>
					<Picker
						label={m.recipe_unit()}
						hideLabel
						placeholder={m.recipe_unit()}
						bind:value={() => ing.unit, (unit) => pick(i, { unit })}
						search={searchUnits}
						create={canCreate ? createUnit : undefined}
					/>
					<Picker
						label={m.recipe_food()}
						hideLabel
						placeholder={m.recipe_food()}
						bind:value={() => ing.food, (food) => pick(i, { food })}
						search={searchFoods}
						create={canCreate ? createFood : undefined}
					/>
					<div class="col-span-3 flex items-center gap-2 lg:col-span-1">
						<Field
							label={m.recipe_note()}
							hideLabel
							placeholder={m.recipe_note()}
							bind:value={ing.note}
							class="min-w-0 flex-1"
							onkeydown={(e: KeyboardEvent) => onEnter(e, i)}
						/>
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
				</div>
				{#if row}
					<div class="grid gap-1.5 rounded-md bg-muted px-3 py-2 text-sm">
						<p class="text-muted-foreground">{m.recipe_parse_from({ text: row.line.input })}</p>
						{#if missingUnit(row.line) && !ing.unit}
							<p class="flex flex-wrap items-center gap-x-3 gap-y-1">
								{m.recipe_parse_missing_unit({ name: row.line.unitText })}
								{#if canCreate}
									<Button
										variant="outline"
										size="sm"
										onclick={() =>
											addUnit(i, row.line.unitName || row.line.unitText, row.line.unitPluralName)}
									>
										{m.recipe_parse_add_unit({ name: row.line.unitName || row.line.unitText })}
									</Button>
								{/if}
							</p>
						{/if}
						{#if missingFood(row.line) && !ing.food && !row.held}
							<p class="flex flex-wrap items-center gap-x-3 gap-y-1">
								{m.recipe_parse_missing_food({ name: row.line.foodText })}
								{#if canCreate}
									<Button variant="outline" size="sm" onclick={() => addFood(i, row.line.foodText)}>
										{m.recipe_parse_add_food({ name: row.line.foodText })}
									</Button>
								{/if}
							</p>
						{/if}
						{#if addError[ing.key]}
							<p class="text-destructive" role="alert">{addError[ing.key]}</p>
						{/if}
					</div>
				{/if}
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
		<Button variant="outline" onclick={() => addAfter(ingredients.length - 1)}>
			{m.recipe_add_ingredient()}
		</Button>
		<Button variant="outline" onclick={() => (pasting = true)}>{m.recipe_add_several()}</Button>
	</div>
{/if}
