<script lang="ts">
	import { resolve } from '$app/paths';
	import { m } from '#lib/paraglide/messages.js';
	import ThemeSwitch from '#lib/theme/ThemeSwitch.svelte';
	import type { LayoutProps } from './$types';

	// The pages in this group need no sign-in.
	let { children }: LayoutProps = $props();
</script>

<div class="min-h-svh">
	<header class="bg-sidebar text-sidebar-foreground">
		<nav class="mx-auto flex max-w-4xl flex-wrap items-center gap-2 px-4 py-2">
			<span class="mr-auto font-semibold text-sidebar-accent-foreground">{m.app_name()}</span>
			<ThemeSwitch compact onBar />
			<a
				href={resolve('/(auth)/login')}
				class="rounded-md px-2.5 py-1.5 text-sm font-medium text-sidebar-accent-foreground outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring"
			>
				{m.public_sign_in()}
			</a>
		</nav>
	</header>
	<main class="mx-auto grid max-w-4xl gap-6 p-4 sm:p-6">
		{@render children()}
	</main>
</div>
