<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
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
	import RecipeCard from '#lib/recipes/RecipeCard.svelte';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const group = $derived(data.group);

	// "Last made" is of a household, and a visitor has none.
	const sorts = SORTS.filter((s) => !s.startsWith('lastMade'));
	const sortLabels: Partial<Record<SortChoice, () => string>> = {
		'': m.recipes_sort_default,
		'name:desc': m.recipes_sort_name_desc,
		'createdAt:desc': m.recipes_sort_newest,
		createdAt: m.recipes_sort_oldest,
		'updatedAt:desc': m.recipes_sort_updated,
		'rating:desc': m.recipes_sort_rating,
		random: m.recipes_sort_random
	};

	// The search text, the sort and the picked tags, categories and tools are in
	// the address, so that Back returns to the same list and a link can open a list.
	const start = page.url.searchParams;
	const picked = (all: Option[], key: string) => {
		const ids = idsParam(start, key);
		return all.filter((o) => ids.includes(o.id));
	};
	const startSort = start.get('sort') ?? '';
	let sort = $state<string>((sorts as readonly string[]).includes(startSort) ? startSort : '');
	// svelte-ignore state_referenced_locally
	let tags = $state<Option[]>(picked(data.group.tags, ORGANIZER_PARAMS.tags));
	// svelte-ignore state_referenced_locally
	let categories = $state<Option[]>(picked(data.group.categories, ORGANIZER_PARAMS.categories));
	// svelte-ignore state_referenced_locally
	let tools = $state<Option[]>(picked(data.group.tools, ORGANIZER_PARAMS.tools));
	let householdId = $state('');
	// With a cookbook in the address, the list has only the recipes of the cookbook.
	const bookSlug = $derived(page.url.searchParams.get('cookbook') ?? '');
	const book = $derived(group.cookbooks.find((b) => b.slug === bookSlug));
	const bookMissing = $derived(bookSlug !== '' && !book);
	// One seed for a visit keeps a random order steady while more pages load.
	const seed = crypto.randomUUID();

	/** Searches a list that the page has already. */
	const within = (all: Option[]) => (q: string) => {
		const text = q.trim().toLocaleLowerCase();
		return Promise.resolve(all.filter((o) => o.name.toLocaleLowerCase().includes(text)));
	};

	const list = new PagedList<RecipeSummary>(async (q, cursor) => {
		if (bookMissing) return { items: [] };
		const choice = sort as SortChoice;
		const { sort: by, order } = sortParams(choice);
		const { data: found } = await api.GET('/api/v1/public/groups/{group}/recipes', {
			params: {
				path: { group: group.slug },
				query: {
					q: q || undefined,
					cookbook: bookSlug || undefined,
					cursor,
					limit: 24,
					sort: by === 'lastMade' ? undefined : by,
					order,
					seed: choice === 'random' ? seed : undefined,
					filter: filterExpression({
						tagIds: tags.map((t) => t.id),
						categoryIds: categories.map((c) => c.id),
						toolIds: tools.map((t) => t.id),
						maxMinutes: 0,
						householdId
					})
				}
			}
		});
		return found;
	});
	list.q = start.get('q') ?? '';
	const searchId = $props.id();
	const filtered = $derived(
		list.q.trim() !== '' ||
			tags.length > 0 ||
			categories.length > 0 ||
			tools.length > 0 ||
			householdId !== ''
	);

	// Reloads at the start and whenever a filter or the sort changes.
	$effect(() => {
		void [sort, tags, categories, tools, householdId, bookSlug, group.slug];
		void list.reload();
	});

	// Puts the search text, the sort and the picked tags, categories and tools in
	// the address after a pause in typing.
	$effect(() => {
		const url = new URL(page.url.href);
		const set = (key: string, value: string) =>
			value ? url.searchParams.set(key, value) : url.searchParams.delete(key);
		const setAll = (key: string, options: Option[]) => {
			url.searchParams.delete(key);
			for (const o of options) url.searchParams.append(key, o.id);
		};
		set('q', list.q.trim());
		set('sort', sort);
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

	const home = $derived(resolve('/(public)/g/[group]', { group: group.slug }));
</script>

<svelte:head>
	<title>{book?.name ?? m.public_recipes_title({ group: group.name })} · {m.app_name()}</title>
</svelte:head>

<div class="grid gap-2">
	<div class="flex flex-wrap items-center gap-3">
		<div class="mr-auto">
			{#if book}
				<p class="text-sm font-medium tracking-wide text-muted-foreground uppercase">
					{m.public_cookbook_of({ household: book.household })}
				</p>
			{/if}
			<h1 class="text-3xl font-semibold tracking-tight break-words">
				{book?.name ?? m.public_recipes_title({ group: group.name })}
			</h1>
		</div>
		<a
			href={resolve('/(public)/g/[group]/finder', { group: group.slug })}
			class={buttonVariants({ variant: 'outline' })}
		>
			{m.public_finder()}
		</a>
	</div>
	{#if bookMissing}
		<Alert tone="error">{m.public_cookbook_missing()}</Alert>
	{:else if book?.description}
		<p class="break-words whitespace-pre-line text-muted-foreground">{book.description}</p>
	{/if}
</div>

{#if group.cookbooks.length > 0}
	<nav aria-label={m.public_cookbooks()} class="flex flex-wrap items-center gap-2 text-sm">
		<span class="font-medium">{m.public_cookbooks()}:</span>
		<!-- The addresses are the address of this page with a query. -->
		<!-- eslint-disable svelte/no-navigation-without-resolve -->
		<a
			href={home}
			aria-current={bookSlug === '' ? 'page' : undefined}
			class={cn('rounded-full border px-3 py-1 hover:bg-accent', bookSlug === '' && 'bg-accent')}
		>
			{m.public_all_recipes()}
		</a>
		{#each group.cookbooks as b (b.id)}
			<a
				href="{home}?cookbook={encodeURIComponent(b.slug)}"
				aria-current={bookSlug === b.slug ? 'page' : undefined}
				class={cn(
					'rounded-full border px-3 py-1 hover:bg-accent',
					bookSlug === b.slug && 'bg-accent'
				)}
			>
				{b.name}
			</a>
		{/each}
		<!-- eslint-enable svelte/no-navigation-without-resolve -->
	</nav>
{/if}

<div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
	<div class="grid gap-1.5">
		<label for={searchId} class="text-sm font-medium">{m.data_search()}</label>
		<input
			id={searchId}
			type="search"
			value={list.q}
			oninput={(e) => list.search(e.currentTarget.value)}
			placeholder={m.recipes_search_placeholder()}
			class="h-9 rounded-md border border-input bg-transparent px-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
		/>
	</div>
	<Select label={m.recipes_sort()} bind:value={sort}>
		{#each sorts as choice (choice)}
			<option value={choice}>{sortLabels[choice]?.()}</option>
		{/each}
	</Select>
	{#if group.households.length > 1}
		<Select label={m.public_households()} bind:value={householdId}>
			<option value="">{m.public_all_households()}</option>
			{#each group.households as h (h.id)}
				<option value={h.id}>{h.name}</option>
			{/each}
		</Select>
	{/if}
	{#if group.tags.length > 0}
		<MultiPicker label={m.data_tags()} bind:values={tags} search={within(group.tags)} />
	{/if}
	{#if group.categories.length > 0}
		<MultiPicker
			label={m.data_categories()}
			bind:values={categories}
			search={within(group.categories)}
		/>
	{/if}
	{#if group.tools.length > 0}
		<MultiPicker label={m.data_tools()} bind:values={tools} search={within(group.tools)} />
	{/if}
</div>

{#if bookMissing}
	<!-- The message above says that the cookbook is gone. -->
{:else if list.failed}
	<Alert tone="error">{m.error_generic()}</Alert>
{:else if list.items.length === 0 && !list.loading}
	<p class="text-muted-foreground">
		{filtered ? m.data_no_matches() : book ? m.public_cookbook_empty() : m.public_empty()}
	</p>
{:else}
	<ul class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" aria-busy={list.loading}>
		{#each list.items as recipe (recipe.id)}
			<li>
				<RecipeCard
					{recipe}
					href={resolve('/(public)/g/[group]/r/[slug]', { group: group.slug, slug: recipe.slug })}
				/>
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
