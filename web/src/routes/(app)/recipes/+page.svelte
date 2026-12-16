<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import CheckList from '#lib/components/ui/check-list.svelte';
	import FilterPill from '#lib/components/ui/filter-pill.svelte';
	import RadioList from '#lib/components/ui/radio-list.svelte';
	import SearchField from '#lib/components/ui/search-field.svelte';
	import { PagedList } from '#lib/data/paged-list.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { Option, RecipeSummary } from '#lib/recipes/draft.js';
	import {
		filterExpression,
		HOUSEHOLD_PARAM,
		householdParam,
		idsParam,
		ORGANIZER_PARAMS,
		SORTS,
		sortParams,
		TIME_CHOICES,
		TIME_PARAM,
		timeParam,
		type SortChoice
	} from '#lib/recipes/list-filter.js';
	import { countedOrganizers, organizersByID } from '#lib/recipes/lookups.js';
	import ArrowUpDown from '@lucide/svelte/icons/arrow-up-down';
	import Heart from '@lucide/svelte/icons/heart';
	import { SvelteMap } from 'svelte/reactivity';
	import { MAX_BULK } from '#lib/recipes/bulk.js';
	import RecipeBulkBar from '#lib/recipes/RecipeBulkBar.svelte';
	import RecipeCard from '#lib/recipes/RecipeCard.svelte';
	import { cn } from '#lib/utils.js';

	type Household = components['schemas']['HouseholdOut'];
	type Cookbook = components['schemas']['CookbookOut'];

	const sortLabels: Record<SortChoice, () => string> = {
		'': m.recipes_sort_default,
		'name:desc': m.recipes_sort_name_desc,
		'createdAt:desc': m.recipes_sort_newest,
		createdAt: m.recipes_sort_oldest,
		'updatedAt:desc': m.recipes_sort_updated,
		'rating:desc': m.recipes_sort_rating,
		'lastMade:desc': m.recipes_sort_made_latest,
		lastMade: m.recipes_sort_made_longest,
		random: m.recipes_sort_random
	};

	// The search text, the sort and the filters are in the address, so that Back
	// returns to the same list and a link can open a list.
	const start = page.url.searchParams;
	const startIds = {
		tags: idsParam(start, ORGANIZER_PARAMS.tags),
		categories: idsParam(start, ORGANIZER_PARAMS.categories),
		tools: idsParam(start, ORGANIZER_PARAMS.tools)
	};
	const startSort = start.get('sort') ?? '';
	let sort = $state<string>((SORTS as readonly string[]).includes(startSort) ? startSort : '');
	let tags = $state<Option[]>([]);
	let categories = $state<Option[]>([]);
	let tools = $state<Option[]>([]);
	// The address has ids only. The list waits for their names.
	let ready = $state(
		startIds.tags.length + startIds.categories.length + startIds.tools.length === 0
	);
	let maxMinutes = $state(timeParam(start));
	let householdId = $state(householdParam(start));
	let favorite = $state(start.get('favorite') === '1');
	let households = $state<Household[]>([]);
	// With a cookbook in the address, the list has only the recipes of the cookbook.
	const bookSlug = $derived(page.url.searchParams.get('cookbook') ?? '');
	let book = $state<Cookbook | undefined>();
	let bookMissing = $state(false);
	// One seed for a visit keeps a random order steady while more pages load.
	const seed = crypto.randomUUID();
	// The recipes to change at once: id to name. The selection stays while
	// the filters change.
	let selecting = $state(false);
	const selected = new SvelteMap<string, string>();

	function toggle(recipe: RecipeSummary, on: boolean) {
		if (on) selected.set(recipe.id, recipe.name);
		else selected.delete(recipe.id);
	}

	const list = new PagedList<RecipeSummary>(async (q, cursor) => {
		const choice = sort as SortChoice;
		const { data } = await api.GET('/api/v1/recipes', {
			params: {
				query: {
					q: q || undefined,
					cookbook: bookSlug || undefined,
					cursor,
					limit: 24,
					...sortParams(choice),
					seed: choice === 'random' ? seed : undefined,
					filter: filterExpression({
						tagIds: tags.map((t) => t.id),
						categoryIds: categories.map((c) => c.id),
						toolIds: tools.map((t) => t.id),
						maxMinutes: Number(maxMinutes),
						householdId,
						favorite
					})
				}
			}
		});
		return data;
	});
	list.q = start.get('q') ?? '';
	const filtersOn = $derived(
		tags.length > 0 ||
			categories.length > 0 ||
			tools.length > 0 ||
			maxMinutes !== '0' ||
			householdId !== '' ||
			favorite
	);
	const filtered = $derived(list.q.trim() !== '' || filtersOn);

	function clearFilters() {
		tags = [];
		categories = [];
		tools = [];
		maxMinutes = '0';
		householdId = '';
		favorite = false;
	}

	function timeLabel(minutes: number): string {
		return minutes % 60 === 0
			? m.recipes_time_hours({ hours: minutes / 60 })
			: m.recipes_minutes({ minutes });
	}
	const timeOptions = [
		{ value: '0', label: m.recipes_any_time() },
		...TIME_CHOICES.map((minutes) => ({ value: String(minutes), label: timeLabel(minutes) }))
	];

	// Without a sort choice, the server puts the best match first when there is
	// a search text, and sorts by name when there is none.
	const sortOptions = $derived(
		SORTS.map((choice) => ({
			value: choice,
			label:
				choice === '' && list.q.trim() !== '' ? m.recipes_sort_best_match() : sortLabels[choice]()
		}))
	);
	const sortLabel = $derived(sortOptions.find((o) => o.value === sort)?.label ?? '');

	/** The text of the pill of a list filter: the name, the one pick, or the number of picks. */
	function pickedLabel(name: string, picked: Option[]): string {
		if (picked.length === 0) return name;
		if (picked.length === 1) return picked[0].name;
		return m.recipes_filter_picked({ list: name, count: picked.length });
	}

	$effect(() => {
		void api.GET('/api/v1/groups/self/households').then((r) => (households = r.data ?? []));
	});

	$effect(() => {
		const slug = bookSlug;
		book = undefined;
		bookMissing = false;
		if (!slug) return;
		void api
			.GET('/api/v1/cookbooks/slug/{slug}', { params: { path: { slug } } })
			.catch(() => undefined)
			.then((r) => {
				// The person went to another list while this one loaded.
				if (slug !== page.url.searchParams.get('cookbook')) return;
				if (r?.data) book = r.data;
				else bookMissing = true;
			});
	});

	$effect(() => {
		if (ready) return;
		void Promise.all([
			organizersByID('tags', startIds.tags),
			organizersByID('categories', startIds.categories),
			organizersByID('tools', startIds.tools)
		]).then((found) => {
			[tags, categories, tools] = found;
			ready = true;
		});
	});

	// Reloads at the start and whenever a filter or the sort changes.
	$effect(() => {
		void [sort, tags, categories, tools, maxMinutes, householdId, favorite, bookSlug];
		if (ready) void list.reload();
	});

	// Puts the search text, the sort and the filters in the address after a pause
	// in typing.
	$effect(() => {
		if (!ready) return;
		const url = new URL(page.url.href);
		const set = (key: string, value: string) =>
			value ? url.searchParams.set(key, value) : url.searchParams.delete(key);
		const setAll = (key: string, picked: Option[]) => {
			url.searchParams.delete(key);
			for (const o of picked) url.searchParams.append(key, o.id);
		};
		set('q', list.q.trim());
		set('sort', sort);
		set('favorite', favorite ? '1' : '');
		set(TIME_PARAM, maxMinutes === '0' ? '' : maxMinutes);
		set(HOUSEHOLD_PARAM, householdId);
		setAll(ORGANIZER_PARAMS.tags, tags);
		setAll(ORGANIZER_PARAMS.categories, categories);
		setAll(ORGANIZER_PARAMS.tools, tools);
		if (url.href === page.url.href) return;
		const timer = setTimeout(() => {
			// Same page, new query: there is no route to resolve.
			// eslint-disable-next-line svelte/no-navigation-without-resolve
			void goto(url, { replace: true, reset: false });
		}, 300);
		return () => clearTimeout(timer);
	});
</script>

<svelte:head><title>{book?.name ?? m.nav_recipes()} · {m.app_name()}</title></svelte:head>

<div class="flex flex-wrap items-center gap-3">
	<div class="mr-auto">
		{#if bookSlug}
			<p class="text-sm font-medium tracking-wide text-muted-foreground uppercase">
				{m.cookbooks_one()}
			</p>
		{/if}
		<h1 class="text-3xl font-semibold tracking-tight break-words">
			{bookSlug ? (book?.name ?? '') : m.nav_recipes()}
		</h1>
	</div>
	{#if !bookSlug}
		<a href={resolve('/(app)/cookbooks')} class={buttonVariants({ variant: 'outline' })}>
			{m.nav_cookbooks()}
		</a>
	{/if}
	<a href={resolve('/(app)/recipes/finder')} class={buttonVariants({ variant: 'outline' })}>
		{m.finder_title()}
	</a>
	<Button
		variant={selecting ? 'default' : 'outline'}
		aria-pressed={selecting}
		onclick={() => {
			selecting = !selecting;
			if (!selecting) selected.clear();
		}}
	>
		{m.bulk_select()}
	</Button>
	<a href={resolve('/(app)/recipes/import')} class={buttonVariants({ variant: 'outline' })}>
		{m.recipes_import()}
	</a>
	<a href={resolve('/(app)/recipes/new')} class={buttonVariants()}>{m.recipes_new()}</a>
</div>

{#if bookSlug}
	<div class="grid gap-2">
		{#if bookMissing}
			<Alert tone="error">{m.cookbooks_not_found()}</Alert>
		{:else if book?.description}
			<p class="break-words whitespace-pre-line text-muted-foreground">{book.description}</p>
		{/if}
		<p class="flex flex-wrap gap-x-4 gap-y-1 text-sm">
			<a class="text-link underline" href={resolve('/(app)/cookbooks')}>{m.cookbooks_back()}</a>
			<a class="text-link underline" href={resolve('/(app)/recipes')}>{m.cookbooks_all_link()}</a>
		</p>
	</div>
{/if}

<div class="grid gap-3" role="search">
	<SearchField
		label={m.recipes_search_label()}
		placeholder={m.recipes_search_placeholder()}
		value={list.q}
		onsearch={(q: string) => list.search(q)}
	/>
	<!-- "relative" places the panel of a pill below the whole row on a phone. -->
	<div
		class="relative flex flex-wrap items-center gap-2"
		role="group"
		aria-label={m.recipes_filters()}
	>
		<button
			type="button"
			aria-pressed={favorite}
			onclick={() => (favorite = !favorite)}
			class={cn(
				'flex h-10 items-center gap-1.5 rounded-full border px-3.5 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
				favorite
					? 'border-primary bg-primary text-primary-foreground'
					: 'border-input bg-card hover:bg-accent hover:text-accent-foreground'
			)}
		>
			<Heart class={cn('size-4', favorite && 'fill-current')} aria-hidden="true" />
			{m.recipes_filter_favorites()}
		</button>
		<FilterPill
			label={maxMinutes === '0' ? m.recipes_filter_time() : timeLabel(Number(maxMinutes))}
			active={maxMinutes !== '0'}
		>
			{#snippet children(close)}
				<RadioList
					legend={m.recipes_max_time()}
					options={timeOptions}
					bind:value={maxMinutes}
					onpicked={close}
				/>
			{/snippet}
		</FilterPill>
		<FilterPill label={pickedLabel(m.data_tags(), tags)} active={tags.length > 0}>
			<CheckList
				label={m.data_tags()}
				hint={m.recipes_tags_hint()}
				bind:values={tags}
				load={(q: string) => countedOrganizers('tags', q)}
			/>
		</FilterPill>
		<FilterPill label={pickedLabel(m.data_categories(), categories)} active={categories.length > 0}>
			<CheckList
				label={m.data_categories()}
				hint={m.recipes_categories_hint()}
				bind:values={categories}
				load={(q: string) => countedOrganizers('categories', q)}
			/>
		</FilterPill>
		<FilterPill label={pickedLabel(m.data_tools(), tools)} active={tools.length > 0}>
			<CheckList
				label={m.data_tools()}
				hint={m.recipes_tools_hint()}
				bind:values={tools}
				load={(q: string) => countedOrganizers('tools', q)}
			/>
		</FilterPill>
		{#if households.length > 1}
			<FilterPill
				label={households.find((h) => h.id === householdId)?.name ?? m.nav_household()}
				active={householdId !== ''}
			>
				{#snippet children(close)}
					<RadioList
						legend={m.nav_household()}
						options={[
							{ value: '', label: m.recipes_all_households() },
							...households.map((h) => ({ value: h.id, label: h.name }))
						]}
						bind:value={householdId}
						onpicked={close}
					/>
				{/snippet}
			</FilterPill>
		{/if}
		{#if filtersOn}
			<button
				type="button"
				class="h-10 rounded-md px-2 text-sm text-link underline outline-none focus-visible:ring-2 focus-visible:ring-ring"
				onclick={clearFilters}
			>
				{m.recipes_clear_filters()}
			</button>
		{/if}
		<FilterPill class="sm:ml-auto" align="end" prefix={m.recipes_sort_prefix()} label={sortLabel}>
			{#snippet icon()}
				<ArrowUpDown class="size-4 shrink-0" aria-hidden="true" />
			{/snippet}
			{#snippet children(close)}
				<RadioList
					legend={m.recipes_sort()}
					options={sortOptions}
					bind:value={sort}
					onpicked={close}
				/>
			{/snippet}
		</FilterPill>
	</div>
</div>

{#if bookMissing}
	<!-- The message above says that the cookbook is gone. -->
{:else if list.failed}
	<Alert tone="error">{m.error_generic()}</Alert>
{:else if !ready}
	<!-- The names of the picked tags, categories and tools are loading. -->
{:else if list.items.length === 0 && !list.loading}
	<div class="grid justify-items-start gap-3">
		<p class="text-muted-foreground">
			{filtered ? m.data_no_matches() : bookSlug ? m.cookbooks_no_recipes() : m.recipes_empty()}
		</p>
		{#if filtered}
			<Button
				variant="outline"
				onclick={() => {
					clearFilters();
					list.search('', 0);
				}}
			>
				{m.recipes_clear_all()}
			</Button>
		{/if}
	</div>
{:else}
	<ul class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" aria-busy={list.loading}>
		{#each list.items as recipe (recipe.id)}
			{@const on = selected.has(recipe.id)}
			<li class={selecting ? cn('relative rounded-xl', on && 'ring-2 ring-primary') : undefined}>
				<RecipeCard {recipe} />
				{#if selecting}
					<!-- Above the link of the card, so that a tap on the box selects. -->
					<label
						class="absolute top-2 left-2 z-10 flex cursor-pointer items-center rounded-md border bg-background/95 p-2 shadow-sm"
					>
						<input
							type="checkbox"
							class="size-5 accent-primary"
							checked={on}
							disabled={!on && selected.size >= MAX_BULK}
							onchange={(e) => toggle(recipe, e.currentTarget.checked)}
						/>
						<span class="sr-only">{m.bulk_select_recipe({ name: recipe.name })}</span>
					</label>
				{/if}
			</li>
		{/each}
	</ul>
{/if}

{#if list.nextCursor}
	<Button
		variant="outline"
		class="justify-self-start"
		disabled={list.loading}
		onclick={() => list.more()}
	>
		{m.data_load_more()}
	</Button>
{/if}

{#if selecting}
	<RecipeBulkBar
		{selected}
		shown={list.items}
		ondone={() => {
			selecting = false;
			selected.clear();
		}}
		onchanged={() => void list.reload()}
	/>
{/if}
