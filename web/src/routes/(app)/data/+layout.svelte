<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const tabs = [
		{ href: resolve('/(app)/data/foods'), label: m.data_foods },
		{ href: resolve('/(app)/data/units'), label: m.data_units },
		{ href: resolve('/(app)/data/labels'), label: m.data_labels },
		{ href: resolve('/(app)/data/tags'), label: m.data_tags },
		{ href: resolve('/(app)/data/categories'), label: m.data_categories },
		{ href: resolve('/(app)/data/tools'), label: m.data_tools }
	];
</script>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.data_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.data_description()}</p>
</div>

<nav class="flex flex-wrap gap-1 border-b pb-2" aria-label={m.data_title()}>
	{#each tabs as tab (tab.href)}
		<a
			href={tab.href}
			aria-current={page.url.pathname === tab.href ? 'page' : undefined}
			class={cn(
				'rounded-md px-3 py-1.5 text-sm hover:bg-accent',
				page.url.pathname === tab.href && 'bg-accent font-medium'
			)}
		>
			{tab.label()}
		</a>
	{/each}
</nav>

{@render children()}
