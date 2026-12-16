<script lang="ts">
	import { resolve } from '$app/paths';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { session } from '#lib/auth/session.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import ThemeButton from '#lib/theme/ThemeButton.svelte';
	import { cn } from '#lib/utils.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const links = [
		{ href: resolve('/(app)'), label: m.nav_home },
		{ href: resolve('/(app)/recipes'), label: m.nav_recipes },
		{ href: resolve('/(app)/planner'), label: m.nav_planner },
		{ href: resolve('/(app)/shopping'), label: m.nav_shopping },
		{ href: resolve('/(app)/data'), label: m.nav_data },
		{ href: resolve('/(app)/household'), label: m.nav_household },
		{ href: resolve('/(app)/profile'), label: m.nav_profile },
		{ href: resolve('/(app)/profile/tokens'), label: m.nav_tokens }
	];
	// The admin pages are for the admins of the instance.
	const adminLink = { href: resolve('/(app)/admin'), label: m.nav_admin };

	// A link is current on its own page and on its sub-pages. The cookbooks are a part of
	// Recipes, and the timeline is a part of Home.
	const sections: Record<string, string[]> = {
		[resolve('/(app)')]: [resolve('/(app)/timeline')],
		[resolve('/(app)/recipes')]: [
			resolve('/(app)/recipes') + '/',
			'/recipe/',
			resolve('/(app)/cookbooks')
		],
		[resolve('/(app)/data')]: [resolve('/(app)/data') + '/'],
		[resolve('/(app)/planner')]: [resolve('/(app)/planner') + '/'],
		[resolve('/(app)/shopping')]: [resolve('/(app)/shopping') + '/'],
		[resolve('/(app)/admin')]: [resolve('/(app)/admin') + '/']
	};
	const isCurrent = (href: string) =>
		page.url.pathname === href ||
		(sections[href] ?? []).some((prefix) => page.url.pathname.startsWith(prefix));

	// The bar is wine in both themes, so its links have their own colours.
	const linkClass =
		'rounded-md border-b-2 border-transparent px-2 py-1.5 text-sm outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring';
	const currentClass =
		'border-sidebar-primary bg-sidebar-accent font-medium text-sidebar-accent-foreground';

	async function signOut() {
		await api.POST('/api/v1/auth/logout');
		session.user = null;
		await goto(resolve('/(auth)/login'));
	}
</script>

<div class="min-h-svh">
	<header class="bg-sidebar text-sidebar-foreground">
		<nav class="mx-auto flex max-w-4xl flex-wrap items-center gap-0.5 px-4 py-2">
			<a
				href={resolve('/(app)')}
				class="mr-3 rounded-md font-semibold text-sidebar-accent-foreground outline-none focus-visible:ring-2 focus-visible:ring-sidebar-ring"
			>
				{m.app_name()}
			</a>
			{#each links as link (link.href)}
				<a
					href={link.href}
					aria-current={isCurrent(link.href) ? 'page' : undefined}
					class={cn(linkClass, isCurrent(link.href) && currentClass)}
				>
					{link.label()}
				</a>
			{/each}
			{#if session.user?.permissions.admin}
				<a
					href={adminLink.href}
					aria-current={isCurrent(adminLink.href) ? 'page' : undefined}
					class={cn(linkClass, isCurrent(adminLink.href) && currentClass)}
				>
					{adminLink.label()}
				</a>
			{/if}
			<span class="ml-auto flex items-center gap-1">
				<ThemeButton />
				<span class="text-sm">{session.user?.username}</span>
				<button
					type="button"
					class="rounded-md px-2 py-1.5 text-sm font-medium text-sidebar-accent-foreground outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring"
					onclick={signOut}
				>
					{m.sign_out()}
				</button>
			</span>
		</nav>
	</header>
	<main class="mx-auto grid max-w-4xl gap-6 p-4 sm:p-6">
		{@render children()}
	</main>
</div>
