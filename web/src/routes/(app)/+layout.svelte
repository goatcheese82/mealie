<script lang="ts">
	import AppNav from '#lib/nav/AppNav.svelte';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<div class="min-h-svh">
	<AppNav />
	<main class="mx-auto grid max-w-4xl gap-6 p-4 sm:p-6">
		{@render children()}
	</main>
</div>
