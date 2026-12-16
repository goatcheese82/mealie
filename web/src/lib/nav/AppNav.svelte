<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import Menu from '@lucide/svelte/icons/menu';
	import X from '@lucide/svelte/icons/x';
	import { afterNavigate, goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import Avatar from '#lib/auth/Avatar.svelte';
	import { session } from '#lib/auth/session.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import ThemeSwitch from '#lib/theme/ThemeSwitch.svelte';
	import { cn } from '#lib/utils.js';
	import NavMenu from './NavMenu.svelte';
	import { currentLink, currentSection, type NavLink, type NavSection } from './sections.js';

	const home = resolve('/(app)');

	// The order: what a household does each day, then what it sets up. The household and
	// the account of the person are in the menu of the person, at the end of the bar.
	const everyday: NavSection[] = [
		{
			id: 'recipes',
			label: m.nav_recipes,
			links: [
				{ href: resolve('/(app)/recipes'), label: m.nav_all_recipes },
				{ href: resolve('/(app)/cookbooks'), label: m.nav_cookbooks },
				{ href: resolve('/(app)/recipes/finder'), label: m.finder_title },
				{ href: resolve('/(app)/timeline'), label: m.timeline_title },
				{ href: resolve('/(app)/recipes/new'), label: m.recipes_new },
				{ href: resolve('/(app)/recipes/import'), label: m.import_title }
			],
			prefixes: ['/recipe/']
		},
		{
			id: 'planner',
			label: m.nav_planner,
			links: [
				{ href: resolve('/(app)/planner'), label: m.nav_meal_plan },
				{ href: resolve('/(app)/planner/rules'), label: m.planner_rules_link },
				{ href: resolve('/(app)/planner/feed'), label: m.planner_feed_link }
			]
		},
		{
			id: 'shopping',
			label: m.nav_shopping,
			links: [{ href: resolve('/(app)/shopping'), label: m.nav_shopping }]
		}
	];
	const data: NavSection = {
		id: 'data',
		label: m.nav_data,
		links: [
			{ href: resolve('/(app)/data/foods'), label: m.data_foods },
			{ href: resolve('/(app)/data/units'), label: m.data_units },
			{ href: resolve('/(app)/data/labels'), label: m.data_labels },
			{ href: resolve('/(app)/data/tags'), label: m.data_tags },
			{ href: resolve('/(app)/data/categories'), label: m.data_categories },
			{ href: resolve('/(app)/data/tools'), label: m.data_tools }
		]
	};
	// The admin pages are for the admins of the instance.
	const admin: NavSection = {
		id: 'admin',
		label: m.nav_admin,
		links: [
			{ href: resolve('/(app)/admin'), label: m.admin_nav_about },
			{ href: resolve('/(app)/admin/users'), label: m.admin_nav_users },
			{ href: resolve('/(app)/admin/groups'), label: m.admin_nav_groups },
			{ href: resolve('/(app)/admin/households'), label: m.admin_nav_households },
			{ href: resolve('/(app)/admin/backups'), label: m.admin_nav_backups },
			{ href: resolve('/(app)/admin/maintenance'), label: m.admin_nav_maintenance },
			{ href: resolve('/(app)/admin/checks'), label: m.admin_nav_checks }
		]
	};
	const profile = resolve('/(app)/profile');
	const household: NavSection = {
		id: 'household',
		label: m.nav_household,
		links: [
			{ href: resolve('/(app)/household'), label: m.nav_household_settings },
			{ href: resolve('/(app)/household/actions'), label: m.household_actions_link },
			{ href: resolve('/(app)/household/webhooks'), label: m.household_webhooks_link },
			{ href: resolve('/(app)/household/notifiers'), label: m.household_notifiers_link }
		]
	};
	const account: NavLink[] = [{ href: resolve('/(app)/profile/tokens'), label: m.nav_tokens }];

	const setup = $derived(session.user?.permissions.admin ? [data, admin] : [data]);
	const groups = $derived([everyday, setup]);
	const here = $derived(currentSection(page.url.pathname, [...everyday, ...setup]));
	const onProfile = $derived(page.url.pathname === profile);
	const onAccount = $derived(
		onProfile || currentLink(page.url.pathname, [...household.links, ...account]) !== undefined
	);
	const isCurrent = (links: NavLink[], link: NavLink) =>
		currentLink(page.url.pathname, links) === link;

	// One menu of the wide bar is open at a time. The small bar has one panel for all.
	let openMenu = $state<string | null>(null);
	let panelOpen = $state(false);
	let panelButton = $state<HTMLButtonElement>();

	afterNavigate(() => {
		openMenu = null;
		panelOpen = false;
	});

	function onPanelKeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape' || !panelOpen) return;
		panelOpen = false;
		panelButton?.focus();
	}

	async function signOut() {
		await api.POST('/api/v1/auth/logout');
		session.user = null;
		await goto(resolve('/(auth)/login'));
	}

	const ring = 'outline-none focus-visible:ring-2 focus-visible:ring-sidebar-ring';
	const current =
		'border-sidebar-primary bg-sidebar-accent font-medium text-sidebar-accent-foreground';
	const menuItem =
		'block rounded-md px-2.5 py-1.5 outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring';
	const panelItem = cn('block rounded-md px-3 py-2 hover:bg-sidebar-accent', ring);
</script>

{#snippet menuLinks(links: NavLink[])}
	<ul class="grid gap-0.5">
		{#each links as link (link.href)}
			<li>
				<!-- The address comes from resolve() above. -->
				<!-- eslint-disable svelte/no-navigation-without-resolve -->
				<a
					href={link.href}
					aria-current={isCurrent(links, link) ? 'page' : undefined}
					class={cn(menuItem, isCurrent(links, link) && 'bg-accent font-medium')}
					onclick={() => (openMenu = null)}
				>
					{link.label()}
				</a>
				<!-- eslint-enable svelte/no-navigation-without-resolve -->
			</li>
		{/each}
	</ul>
{/snippet}

{#snippet panelLinks(links: NavLink[])}
	<ul class="grid gap-0.5 pb-2 pl-3">
		{#each links as link (link.href)}
			<li>
				<!-- The address comes from resolve() above. -->
				<!-- eslint-disable svelte/no-navigation-without-resolve -->
				<a
					href={link.href}
					aria-current={isCurrent(links, link) ? 'page' : undefined}
					class={cn(
						panelItem,
						isCurrent(links, link) && 'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
					)}
					onclick={() => (panelOpen = false)}
				>
					{link.label()}
				</a>
				<!-- eslint-enable svelte/no-navigation-without-resolve -->
			</li>
		{/each}
	</ul>
{/snippet}

{#snippet person()}
	<span class="flex flex-col items-center gap-0.5">
		<Avatar user={session.user} />
		<span class="max-w-24 truncate text-xs leading-none">{session.user?.username}</span>
	</span>
{/snippet}

<header class="bg-sidebar text-sidebar-foreground">
	<!-- The Escape key of the buttons and links inside comes up to this element. -->
	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<nav aria-label={m.nav_label()} class="mx-auto max-w-4xl px-4 py-1.5" onkeydown={onPanelKeydown}>
		<div class="flex items-center gap-1">
			<a
				href={home}
				aria-current={page.url.pathname === home ? 'page' : undefined}
				class={cn(
					'mr-2 rounded-md border-b-2 border-transparent px-1.5 py-1.5 font-semibold text-sidebar-accent-foreground',
					page.url.pathname === home && 'border-sidebar-primary',
					ring
				)}
			>
				{m.app_name()}
			</a>

			<!-- The wide bar: the sections in their groups, each with its menu. -->
			{#each groups as group, i (i)}
				{#if i > 0}
					<span class="mx-1.5 hidden h-5 w-px bg-sidebar-border md:block" aria-hidden="true"></span>
				{/if}
				<ul class="hidden items-center gap-0.5 md:flex">
					{#each group as section (section.id)}
						<li>
							{#if section.links.length === 1}
								<!-- The address comes from resolve() above. -->
								<!-- eslint-disable svelte/no-navigation-without-resolve -->
								<a
									href={section.links[0].href}
									aria-current={here === section ? 'page' : undefined}
									class={cn(
										'block rounded-md border-b-2 border-transparent px-2.5 py-1.5 text-sm hover:bg-sidebar-accent',
										here === section && current,
										ring
									)}
								>
									{section.label()}
								</a>
								<!-- eslint-enable svelte/no-navigation-without-resolve -->
							{:else}
								<NavMenu
									label={section.label()}
									href={section.links[0].href}
									current={here === section}
									open={openMenu === section.id}
									onopen={(open) => (openMenu = open ? section.id : null)}
								>
									{@render menuLinks(section.links)}
								</NavMenu>
							{/if}
						</li>
					{/each}
				</ul>
			{/each}

			<!-- The person: the picture and the name go to the profile. The menu next to them
			     has the household, the API tokens, the theme and the sign-out. -->
			<div class="ml-auto hidden md:block">
				<NavMenu
					label={m.nav_account()}
					href={profile}
					link={person}
					current={onAccount}
					open={openMenu === 'account'}
					onopen={(open) => (openMenu = open ? 'account' : null)}
					align="end"
				>
					<p class="px-2.5 pt-1 pb-1.5 text-xs text-muted-foreground">{household.label()}</p>
					{@render menuLinks(household.links)}
					<div class="my-1.5 border-t"></div>
					{@render menuLinks(account)}
					<div class="my-1.5 border-t"></div>
					<div class="grid gap-1.5 px-2.5 py-1.5">
						<span class="text-xs text-muted-foreground">{m.theme_label()}</span>
						<ThemeSwitch />
					</div>
					<div class="my-1.5 border-t"></div>
					<button type="button" class={cn(menuItem, 'w-full text-left')} onclick={signOut}>
						{m.sign_out()}
					</button>
				</NavMenu>
			</div>

			<!-- The small bar: the person, and one button that opens all sections below it. -->
			<a
				href={profile}
				aria-current={onProfile ? 'page' : undefined}
				aria-label={m.nav_profile_of({ name: session.user?.username ?? '' })}
				class={cn(
					'ml-auto rounded-md border-b-2 border-transparent px-2 py-1 hover:bg-sidebar-accent md:hidden',
					onProfile && current,
					ring
				)}
			>
				{@render person()}
			</a>
			<button
				type="button"
				bind:this={panelButton}
				aria-expanded={panelOpen}
				aria-controls="app-nav-panel"
				class={cn(
					'flex items-center gap-2 rounded-md px-2.5 py-2 text-sm font-medium text-sidebar-accent-foreground hover:bg-sidebar-accent md:hidden',
					panelOpen && 'bg-sidebar-accent',
					ring
				)}
				onclick={() => (panelOpen = !panelOpen)}
			>
				{#if panelOpen}
					<X class="size-4" aria-hidden="true" />
				{:else}
					<Menu class="size-4" aria-hidden="true" />
				{/if}
				{m.nav_menu()}
			</button>
		</div>

		<div id="app-nav-panel" hidden={!panelOpen} class="grid gap-0.5 pt-2 pb-1 md:hidden">
			{#each [...groups, [household]] as group, i (i)}
				{#if i > 0}<div class="my-1.5 border-t border-sidebar-border"></div>{/if}
				{#each group as section (section.id)}
					{#if section.links.length === 1}
						<!-- The address comes from resolve() above. -->
						<!-- eslint-disable svelte/no-navigation-without-resolve -->
						<a
							href={section.links[0].href}
							aria-current={here === section ? 'page' : undefined}
							class={cn(
								panelItem,
								'font-medium text-sidebar-accent-foreground',
								here === section && 'bg-sidebar-accent'
							)}
							onclick={() => (panelOpen = false)}
						>
							{section.label()}
						</a>
						<!-- eslint-enable svelte/no-navigation-without-resolve -->
					{:else}
						<details
							name="app-nav"
							open={here === section || currentLink(page.url.pathname, section.links) !== undefined}
							class="group"
						>
							<summary
								class={cn(
									'flex cursor-pointer list-none items-center justify-between rounded-md px-3 py-2 font-medium text-sidebar-accent-foreground hover:bg-sidebar-accent [&::-webkit-details-marker]:hidden',
									ring
								)}
							>
								{section.label()}
								<ChevronDown
									class="size-4 transition-transform group-open:rotate-180"
									aria-hidden="true"
								/>
							</summary>
							{@render panelLinks(section.links)}
						</details>
					{/if}
				{/each}
			{/each}
			{#each account as link (link.href)}
				<!-- The address comes from resolve() above. -->
				<!-- eslint-disable svelte/no-navigation-without-resolve -->
				<a
					href={link.href}
					aria-current={isCurrent(account, link) ? 'page' : undefined}
					class={cn(
						panelItem,
						'font-medium text-sidebar-accent-foreground',
						isCurrent(account, link) && 'bg-sidebar-accent'
					)}
					onclick={() => (panelOpen = false)}
				>
					{link.label()}
				</a>
				<!-- eslint-enable svelte/no-navigation-without-resolve -->
			{/each}
			<div class="my-1.5 border-t border-sidebar-border"></div>
			<div class="flex items-center justify-between gap-3 px-3 py-1.5">
				<span class="font-medium text-sidebar-accent-foreground">{m.theme_label()}</span>
				<ThemeSwitch onBar />
			</div>
			<button
				type="button"
				class={cn(panelItem, 'w-full text-left font-medium text-sidebar-accent-foreground')}
				onclick={signOut}
			>
				{m.sign_out()}
			</button>
		</div>
	</nav>
</header>
