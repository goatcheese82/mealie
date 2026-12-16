<script lang="ts">
	import type { LayoutProps } from './$types';
	import { m } from '#lib/paraglide/messages.js';
	import ThemeSwitch from '#lib/theme/ThemeSwitch.svelte';

	let { children }: LayoutProps = $props();
</script>

<main class="flex min-h-svh flex-col items-center justify-center gap-6 bg-sidebar p-6">
	<p class="text-2xl font-semibold tracking-tight text-sidebar-accent-foreground">{m.app_name()}</p>
	<div class="w-full max-w-sm">
		{@render children()}
	</div>
	<ThemeSwitch compact onBar />
</main>
