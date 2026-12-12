<script lang="ts">
	import type { LayoutProps } from './$types';
	import { m } from '#lib/paraglide/messages.js';

	let { children }: LayoutProps = $props();
</script>

<main class="flex min-h-svh flex-col items-center justify-center gap-6 bg-muted/40 p-6">
	<p class="text-2xl font-semibold tracking-tight">{m.app_name()}</p>
	<div class="w-full max-w-sm">
		{@render children()}
	</div>
</main>
