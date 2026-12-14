<script lang="ts">
	import { resolve } from '$app/paths';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { LayoutProps } from './$types';

	// The pages in this group need no sign-in.
	let { children }: LayoutProps = $props();
</script>

<div class="min-h-svh">
	<header class="border-b">
		<nav class="mx-auto flex max-w-4xl flex-wrap items-center gap-3 px-4 py-2">
			<span class="mr-auto font-semibold">{m.app_name()}</span>
			<a href={resolve('/(auth)/login')} class={buttonVariants({ variant: 'ghost', size: 'sm' })}>
				{m.public_sign_in()}
			</a>
		</nav>
	</header>
	<main class="mx-auto grid max-w-4xl gap-6 p-4 sm:p-6">
		{@render children()}
	</main>
</div>
