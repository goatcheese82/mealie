<script lang="ts">
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Trash from '@lucide/svelte/icons/trash-2';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import {
		entryName,
		orderLists,
		scaleText,
		weekLists,
		type PlanEntry
	} from '#lib/planner/entries.js';
	import EntryForm from '#lib/planner/EntryForm.svelte';
	import { typeLabel } from '#lib/planner/labels.js';
	import {
		addDays,
		dayLabel,
		isDay,
		localDay,
		rangeLabel,
		weekDays,
		weekStart
	} from '#lib/planner/week.js';
	import { moved } from '#lib/recipes/move.js';
	import AddRecipes from '#lib/shopping/AddRecipes.svelte';
	import { planRecipes } from '#lib/shopping/recipes.js';
	import { cn } from '#lib/utils.js';

	const today = localDay();
	// The first day of the week of the household. The page waits for it.
	let firstDay = $state<number | undefined>();
	const wanted = $derived(page.url.searchParams.get('day') ?? '');
	const selected = $derived(isDay(wanted) ? wanted : today);
	const start = $derived(firstDay === undefined ? undefined : weekStart(selected, firstDay));
	const days = $derived(start ? weekDays(start) : []);

	let entries = $state<PlanEntry[]>([]);
	// The week that the entries are for.
	let loaded = $state('');
	let error = $state('');
	const lists = $derived(weekLists(entries, days));

	// The list with an open form for a new entry: a day, or "week".
	let adding = $state('');
	// The entry with an open form, and the entry that asks before it is deleted.
	let editing = $state('');
	let confirming = $state('');
	// The form that puts the recipes of the week on a shopping list.
	let toList = $state(false);
	const weekRecipes = $derived(planRecipes(entries));

	$effect(() => {
		void api
			.GET('/api/v1/households/self')
			.then(({ data }) => (firstDay = data?.firstDayOfWeek ?? 0))
			.catch(() => (firstDay = 0));
	});

	async function load(week: string) {
		const result = await api
			.GET('/api/v1/meal-plan/entries', { params: { query: { from: week, to: addDays(week, 6) } } })
			.catch(() => undefined);
		// The person went to another week while this one loaded.
		if (week !== start) return;
		if (!result?.data) {
			error = problemMessage(result?.error, m.planner_load_failed());
			return;
		}
		entries = result.data.items;
		loaded = week;
	}

	$effect(() => {
		if (!start) return;
		adding = '';
		editing = '';
		confirming = '';
		toList = false;
		error = '';
		void load(start);
	});

	async function show(day: string) {
		const url = new URL(page.url.href);
		url.searchParams.set('day', day);
		// Same page, new query: there is no route to resolve.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		await goto(url, { reset: false });
	}

	async function changed() {
		adding = '';
		editing = '';
		if (start) await load(start);
	}

	async function remove(entry: PlanEntry) {
		error = '';
		const result = await api
			.DELETE('/api/v1/meal-plan/entries/{id}', { params: { path: { id: entry.id } } })
			.catch(() => undefined);
		// 404: another person removed it.
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
		}
		confirming = '';
		if (start) await load(start);
	}

	async function move(list: PlanEntry[], index: number, by: number) {
		error = '';
		const next = moved(list, index, by);
		if (next === list) return;
		const result = await api
			.PUT('/api/v1/meal-plan/order', { body: { lists: orderLists(next) } })
			.catch(() => undefined);
		if (result?.response.status === 409) error = m.planner_changed();
		else if (!result?.response.ok) error = problemMessage(result?.error, m.error_generic());
		if (start) await load(start);
	}
</script>

<svelte:head><title>{m.planner_title()} · {m.app_name()}</title></svelte:head>

{#snippet entryList(list: PlanEntry[])}
	{#if list.length === 0}
		<p class="text-sm text-muted-foreground">{m.planner_empty()}</p>
	{:else}
		<ul class="grid gap-2">
			{#each list as entry, i (entry.id)}
				{@const name = entryName(entry)}
				<li class="grid gap-2 border-b pb-2 last:border-b-0 last:pb-0">
					<div class="flex flex-wrap items-start gap-x-3 gap-y-1">
						{#if entry.recipe?.image}
							<img
								src={entry.recipe.image.small}
								alt=""
								loading="lazy"
								decoding="async"
								class="size-12 shrink-0 rounded-md bg-muted object-cover"
							/>
						{/if}
						<div class="min-w-0 flex-1 basis-40">
							<p class="text-xs font-medium tracking-wide text-muted-foreground uppercase">
								{typeLabel[entry.entryType]()}
							</p>
							<p class="font-medium break-words">
								{#if entry.recipe}
									<a
										href={resolve('/(app)/recipe/[slug]', { slug: entry.recipe.slug })}
										class="text-primary underline-offset-4 hover:underline"
									>
										{name}
									</a>
								{:else}
									{name}
								{/if}
								{#if scaleText(entry.recipeScale)}
									<span class="ml-1 text-sm font-normal text-muted-foreground">
										{scaleText(entry.recipeScale)}
									</span>
								{/if}
							</p>
							{#if entry.recipe && entry.title}
								<p class="text-sm text-muted-foreground">
									{m.planner_recipe_of({ name: entry.recipe.name })}
								</p>
							{/if}
							{#if entry.note}
								<p class="text-sm break-words whitespace-pre-line text-muted-foreground">
									{entry.note}
								</p>
							{/if}
						</div>
						<div class="flex flex-wrap items-center gap-1">
							{#if confirming === entry.id}
								<span class="text-sm">{m.data_delete_confirm({ name })}</span>
								<Button variant="destructive" size="sm" onclick={() => remove(entry)}>
									{m.data_delete()}
								</Button>
								<Button variant="outline" size="sm" onclick={() => (confirming = '')}>
									{m.cancel()}
								</Button>
							{:else}
								<Button
									variant="ghost"
									size="icon"
									disabled={i === 0}
									aria-label={m.recipe_move_up({ name })}
									onclick={() => move(list, i, -1)}
								>
									<ArrowUp class="size-4" aria-hidden="true" />
								</Button>
								<Button
									variant="ghost"
									size="icon"
									disabled={i === list.length - 1}
									aria-label={m.recipe_move_down({ name })}
									onclick={() => move(list, i, 1)}
								>
									<ArrowDown class="size-4" aria-hidden="true" />
								</Button>
								<Button
									variant="ghost"
									size="icon"
									aria-label={m.data_edit_named({ name })}
									aria-expanded={editing === entry.id}
									onclick={() => {
										editing = editing === entry.id ? '' : entry.id;
										adding = '';
									}}
								>
									<Pencil class="size-4" aria-hidden="true" />
								</Button>
								<Button
									variant="ghost"
									size="icon"
									aria-label={m.data_delete_named({ name })}
									onclick={() => (confirming = entry.id)}
								>
									<Trash class="size-4" aria-hidden="true" />
								</Button>
							{/if}
						</div>
					</div>
					{#if editing === entry.id && firstDay !== undefined}
						<EntryForm
							{entry}
							day={entry.day}
							wholeWeek={entry.wholeWeek}
							{firstDay}
							onsaved={changed}
							oncancel={() => (editing = '')}
						/>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
{/snippet}

{#snippet listCard(key: string, title: string, hint: string, addLabel: string, list: PlanEntry[])}
	<section
		class={cn(
			'rounded-xl border bg-card p-4 text-card-foreground shadow-sm sm:p-5',
			key === today && 'border-primary'
		)}
		aria-current={key === today ? 'date' : undefined}
	>
		<div class="mb-3 flex flex-wrap items-center gap-x-3 gap-y-2">
			<h2 class="text-lg font-semibold">{title}</h2>
			{#if key === today}
				<span class="rounded-md bg-primary px-2 py-0.5 text-xs font-medium text-primary-foreground">
					{m.planner_today()}
				</span>
			{/if}
			<Button
				variant="outline"
				size="sm"
				class="ml-auto"
				aria-label={addLabel}
				aria-expanded={adding === key}
				onclick={() => {
					adding = adding === key ? '' : key;
					editing = '';
				}}
			>
				{m.planner_add()}
			</Button>
		</div>
		{#if hint}<p class="mb-3 text-sm text-muted-foreground">{hint}</p>{/if}
		{@render entryList(list)}
		{#if adding === key && start && firstDay !== undefined}
			<div class="mt-3">
				<EntryForm
					day={key === 'week' ? start : key}
					wholeWeek={key === 'week'}
					{firstDay}
					onsaved={changed}
					oncancel={() => (adding = '')}
				/>
			</div>
		{/if}
	</section>
{/snippet}

<div class="flex flex-wrap items-end gap-x-6 gap-y-3">
	<div>
		<h1 class="text-3xl font-semibold tracking-tight">{m.planner_title()}</h1>
		<p class="mt-1 text-sm text-muted-foreground">{m.planner_intro()}</p>
	</div>
	<div class="ml-auto flex flex-wrap gap-2">
		<a href={resolve('/(app)/planner/feed')} class={buttonVariants({ variant: 'outline' })}>
			{m.planner_feed_link()}
		</a>
		<a href={resolve('/(app)/planner/rules')} class={buttonVariants({ variant: 'outline' })}>
			{m.planner_rules_link()}
		</a>
	</div>
</div>

{#if start}
	<div class="flex flex-wrap items-center gap-2">
		<Button variant="outline" onclick={() => show(addDays(start, -7))}>
			{m.planner_previous()}
		</Button>
		<Button variant="outline" onclick={() => show(today)} disabled={days.includes(today)}>
			{m.planner_this_week()}
		</Button>
		<Button variant="outline" onclick={() => show(addDays(start, 7))}>{m.planner_next()}</Button>
		<!-- The text is always in the page, so a screen reader hears when the week changes. -->
		<p class="ml-auto font-medium" role="status">
			{rangeLabel(start, addDays(start, 6), getLocale())}
		</p>
	</div>
{/if}

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if start && loaded === start}
	<div>
		<Button
			variant="outline"
			aria-expanded={toList}
			disabled={weekRecipes.recipes.length === 0}
			onclick={() => (toList = !toList)}
		>
			{m.planner_to_list()}
		</Button>
	</div>
	{#if toList}
		<AddRecipes
			recipes={weekRecipes.recipes}
			without={weekRecipes.without}
			listName={m.planner_list_name({ range: rangeLabel(start, addDays(start, 6), getLocale()) })}
			onclose={() => (toList = false)}
		/>
	{/if}
	{@render listCard(
		'week',
		m.planner_week_list(),
		m.planner_week_list_hint(),
		m.planner_add_for_week(),
		lists.week
	)}
	{#each days as day (day)}
		{@const label = dayLabel(day, getLocale())}
		{@render listCard(day, label, '', m.planner_add_for({ day: label }), lists.days[day] ?? [])}
	{/each}
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.planner_loading()}</p>
{/if}
