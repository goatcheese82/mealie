<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import MultiPicker from '#lib/components/ui/multi-picker.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { PagedList } from '#lib/data/paged-list.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { Option, RecipeSummary } from '#lib/recipes/draft.js';
	import {
		filterExpression,
		idsParam,
		ORGANIZER_PARAMS,
		SORTS,
		sortParams,
		type SortChoice
	} from '#lib/recipes/list-filter.js';
	import {
		organizersByID,
		searchCategories,
		searchTags,
		searchTools
	} from '#lib/recipes/lookups.js';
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

	// The search text, the sort, the tags, the categories and the tools are in the
	// address, so that Back returns to the same list and a link can open a list.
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
	let maxMinutes = $state('0');
	let householdId = $state('');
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
	const searchId = $props.id();
	const filtered = $derived(
		list.q.trim() !== '' ||
			tags.length > 0 ||
			categories.length > 0 ||
			tools.length > 0 ||
			maxMinutes !== '0' ||
			householdId !== '' ||
			favorite
	);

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

	// Puts the search text, the sort and the picked tags, categories and tools in
	// the address after a pause in typing.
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

<div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-[2fr_1fr_1fr]">
	<div class="grid gap-1.5 sm:col-span-2 lg:col-span-1">
		<label for={searchId} class="text-sm font-medium">{m.data_search()}</label>
		<input
			id={searchId}
			type="search"
			value={list.q}
			oninput={(e) => list.search(e.currentTarget.value)}
			placeholder={m.recipes_search_placeholder()}
			class="h-9 rounded-md border border-input bg-card px-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
		/>
	</div>
	<Select label={m.recipes_sort()} bind:value={sort}>
		{#each SORTS as choice (choice)}
			<option value={choice}>{sortLabels[choice]()}</option>
		{/each}
	</Select>
	<Select label={m.recipes_max_time()} bind:value={maxMinutes}>
		<option value="0">{m.recipes_any_time()}</option>
		{#each [15, 30, 45, 60, 120] as minutes (minutes)}
			<option value={String(minutes)}>{m.recipes_minutes({ minutes })}</option>
		{/each}
	</Select>
	<MultiPicker label={m.data_tags()} bind:values={tags} search={searchTags} />
	<MultiPicker label={m.data_categories()} bind:values={categories} search={searchCategories} />
	<MultiPicker label={m.data_tools()} bind:values={tools} search={searchTools} />
	{#if households.length > 1}
		<Select label={m.nav_household()} bind:value={householdId}>
			<option value="">{m.recipes_all_households()}</option>
			{#each households as h (h.id)}
				<option value={h.id}>{h.name}</option>
			{/each}
		</Select>
	{/if}
	<div class="self-end pb-2">
		<Checkbox label={m.recipes_only_favorites()} bind:checked={favorite} />
	</div>
</div>

{#if bookMissing}
	<!-- The message above says that the cookbook is gone. -->
{:else if list.failed}
	<Alert tone="error">{m.error_generic()}</Alert>
{:else if !ready}
	<!-- The names of the picked tags, categories and tools are loading. -->
{:else if list.items.length === 0 && !list.loading}
	<p class="text-muted-foreground">
		{filtered ? m.data_no_matches() : bookSlug ? m.cookbooks_no_recipes() : m.recipes_empty()}
	</p>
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
