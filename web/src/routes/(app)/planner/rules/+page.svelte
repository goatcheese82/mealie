<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import RowActions from '#lib/data/RowActions.svelte';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { ENTRY_TYPES, type EntryType, type PlanRule } from '#lib/planner/entries.js';
	import { typeLabel, weekdayLabel } from '#lib/planner/labels.js';
	import { buildFilter, type RuleParts } from '#lib/planner/rule-filter.js';
	import { WEEKDAYS, type Weekday } from '#lib/planner/week.js';
	import type { Option } from '#lib/recipes/draft.js';
	import { readFilter, type ReadFilter } from '#lib/recipes/filter-names.js';
	import FilterFields from '#lib/recipes/FilterFields.svelte';

	/** A rule with the names of what its filter has, when the form can read the filter. */
	type Row = ReadFilter & { rule: PlanRule };

	// Weeks start on Monday in this list, as in most calendars.
	const dayChoices: Weekday[] = [...WEEKDAYS.slice(1), WEEKDAYS[0]];

	let rows = $state<Row[]>([]);
	let loaded = $state(false);
	let error = $state('');

	// The form. `editing` is the id of the rule that it changes, or "new".
	let editing = $state('');
	let weekday = $state('');
	let entryType = $state('');
	let tags = $state<Option[]>([]);
	let categories = $state<Option[]>([]);
	let tools = $state<Option[]>([]);
	let asText = $state(false);
	let filterText = $state('');
	let busy = $state(false);
	let formError = $state('');

	const ids = (list: Option[]) => list.map((o) => o.id);
	const names = (list: Option[]) => list.map((o) => o.name).join(', ');
	const partsOfForm = (): RuleParts => ({
		tagIds: ids(tags),
		categoryIds: ids(categories),
		toolIds: ids(tools)
	});

	const row = async (rule: PlanRule): Promise<Row> => ({
		rule,
		...(await readFilter(rule.filter))
	});

	async function load() {
		const result = await api.GET('/api/v1/meal-plan/rules').catch(() => undefined);
		if (!result?.data) {
			error = problemMessage(result?.error, m.error_generic());
			return;
		}
		rows = await Promise.all(result.data.items.map(row));
		loaded = true;
	}

	$effect(() => {
		void load();
	});

	function ruleName(rule: PlanRule): string {
		return m.planner_rule_name({
			day: rule.weekday ? weekdayLabel(rule.weekday) : m.planner_rule_every_day(),
			meal: rule.entryType ? typeLabel[rule.entryType]() : m.planner_rule_every_meal()
		});
	}

	function open(r?: Row) {
		editing = r?.rule.id ?? 'new';
		weekday = r?.rule.weekday ?? '';
		entryType = r?.rule.entryType ?? '';
		tags = r?.parts?.tags ?? [];
		categories = r?.parts?.categories ?? [];
		tools = r?.parts?.tools ?? [];
		// A filter that the form cannot read stays text.
		asText = !!r && !r.parts;
		filterText = r?.rule.filter ?? '';
		formError = '';
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		const filter = asText ? filterText.trim() : buildFilter(partsOfForm());
		if (filter === '') {
			formError = m.planner_rule_error_empty();
			return;
		}
		const body = {
			weekday: (weekday || undefined) as Weekday | undefined,
			entryType: (entryType || undefined) as EntryType | undefined,
			filter
		};
		busy = true;
		formError = '';
		const result = await (
			editing === 'new'
				? api.POST('/api/v1/meal-plan/rules', { body })
				: api.PUT('/api/v1/meal-plan/rules/{id}', { params: { path: { id: editing } }, body })
		).catch(() => undefined);
		busy = false;
		if (!result?.data) {
			formError = problemMessage(result?.error, m.error_generic());
			return;
		}
		editing = '';
		await load();
	}

	async function remove(rule: PlanRule) {
		error = '';
		const result = await api
			.DELETE('/api/v1/meal-plan/rules/{id}', { params: { path: { id: rule.id } } })
			.catch(() => undefined);
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
		}
		if (editing === rule.id) editing = '';
		await load();
	}
</script>

<svelte:head><title>{m.planner_rules_title()} · {m.app_name()}</title></svelte:head>

{#snippet form()}
	<form class="grid gap-4 rounded-lg border bg-muted/30 p-4" onsubmit={save} novalidate>
		<div class="grid gap-4 sm:grid-cols-2">
			<Select label={m.planner_day()} bind:value={weekday}>
				<option value="">{m.planner_rule_every_day()}</option>
				{#each dayChoices as day (day)}
					<option value={day}>{weekdayLabel(day)}</option>
				{/each}
			</Select>
			<Select label={m.planner_meal()} bind:value={entryType}>
				<option value="">{m.planner_rule_every_meal()}</option>
				{#each ENTRY_TYPES as t (t)}
					<option value={t}>{typeLabel[t]()}</option>
				{/each}
			</Select>
		</div>
		<FilterFields bind:tags bind:categories bind:tools bind:asText bind:text={filterText} />
		{#if formError}<Alert tone="error">{formError}</Alert>{/if}
		<div class="flex flex-wrap gap-2">
			<Button type="submit" disabled={busy}>{m.data_save()}</Button>
			<Button variant="outline" onclick={() => (editing = '')}>{m.cancel()}</Button>
		</div>
	</form>
{/snippet}

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.planner_rules_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.planner_rules_intro()}</p>
</div>

<div class="flex flex-wrap gap-2">
	<Button onclick={() => open()} aria-expanded={editing === 'new'}>{m.planner_rule_add()}</Button>
	<a href={resolve('/(app)/planner')} class={buttonVariants({ variant: 'outline' })}>
		{m.planner_rules_back()}
	</a>
</div>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if editing === 'new'}
	{@render form()}
{/if}

<Card>
	{#if loaded && rows.length === 0}
		<p class="text-sm text-muted-foreground">{m.planner_rules_empty()}</p>
	{:else}
		<ul class="grid gap-3">
			{#each rows as r (r.rule.id)}
				{@const rule = r.rule}
				<li class="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0">
					<div class="flex flex-wrap items-start gap-x-3 gap-y-2">
						<div class="min-w-0 flex-1 basis-56">
							<p class="font-medium">
								{rule.weekday ? weekdayLabel(rule.weekday) : m.planner_rule_every_day()}
								·
								{rule.entryType ? typeLabel[rule.entryType]() : m.planner_rule_every_meal()}
							</p>
							{#if r.parts}
								<ul class="text-sm text-muted-foreground">
									{#if r.parts.tags.length > 0}
										<li>{m.planner_rule_summary_tags({ names: names(r.parts.tags) })}</li>
									{/if}
									{#if r.parts.categories.length > 0}
										<li>
											{m.planner_rule_summary_categories({ names: names(r.parts.categories) })}
										</li>
									{/if}
									{#if r.parts.tools.length > 0}
										<li>{m.planner_rule_summary_tools({ names: names(r.parts.tools) })}</li>
									{/if}
								</ul>
							{:else}
								<p class="font-mono text-xs [overflow-wrap:anywhere] text-muted-foreground">
									{rule.filter}
								</p>
							{/if}
							{#if r.missing}
								<p class="text-sm text-destructive">{m.planner_rule_missing()}</p>
							{/if}
						</div>
						<div class="flex flex-wrap items-center gap-2">
							<RowActions
								name={ruleName(rule)}
								onedit={() => open(r)}
								ondelete={() => remove(rule)}
							/>
						</div>
					</div>
					{#if editing === rule.id}
						{@render form()}
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</Card>
