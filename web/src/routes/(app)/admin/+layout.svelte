<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import Alert from '#lib/components/ui/alert.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();

	const links = [
		{ href: resolve('/(app)/admin'), label: m.admin_nav_about, exact: true },
		{ href: resolve('/(app)/admin/users'), label: m.admin_nav_users, exact: false },
		{ href: resolve('/(app)/admin/groups'), label: m.admin_nav_groups, exact: false },
		{ href: resolve('/(app)/admin/households'), label: m.admin_nav_households, exact: false },
		{ href: resolve('/(app)/admin/backups'), label: m.admin_nav_backups, exact: false },
		{ href: resolve('/(app)/admin/maintenance'), label: m.admin_nav_maintenance, exact: false },
		{ href: resolve('/(app)/admin/checks'), label: m.admin_nav_checks, exact: false }
	];
	const current = (href: string, exact: boolean) =>
		page.url.pathname === href || (!exact && page.url.pathname.startsWith(href + '/'));
</script>

<nav aria-label={m.admin_nav_label()} class="-mb-2 flex flex-wrap gap-1 border-b pb-2">
	{#each links as link (link.href)}
		<a
			href={link.href}
			aria-current={current(link.href, link.exact) ? 'page' : undefined}
			class={cn(
				'rounded-md px-3 py-1.5 text-sm hover:bg-accent',
				current(link.href, link.exact) && 'bg-accent font-medium'
			)}
		>
			{link.label()}
		</a>
	{/each}
</nav>

{#if data.user.permissions.admin}
	{@render children()}
{:else}
	<Alert>{m.admin_only()}</Alert>
{/if}
