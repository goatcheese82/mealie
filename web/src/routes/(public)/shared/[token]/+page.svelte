<script lang="ts">
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import RecipeBody from '#lib/recipes/RecipeBody.svelte';
	import { dayText } from '#lib/social/marks.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const recipe = $derived(data.shared.recipe);
</script>

<svelte:head>
	<title>{recipe.name} · {m.app_name()}</title>
	<!-- The address is a secret: a link on the page must not send it to another site. -->
	<meta name="referrer" content="no-referrer" />
	<meta name="robots" content="noindex" />
</svelte:head>

<article class="grid gap-6">
	<header class="grid gap-3">
		<h1 class="text-3xl font-semibold tracking-tight break-words">{recipe.name}</h1>
		<p class="rounded-md bg-muted px-3 py-2 text-sm">
			{m.shared_note({ date: dayText(data.shared.expiresAt, getLocale()) })}
		</p>
	</header>
	<RecipeBody {recipe} />
	<footer class="flex flex-wrap items-center gap-3 border-t pt-4">
		<!-- The server gives this file. It is not a page of the app. -->
		<!-- eslint-disable svelte/no-navigation-without-resolve -->
		<a
			href={data.shared.exportUrl}
			download="{recipe.slug}.zip"
			class={buttonVariants({ variant: 'outline' })}
		>
			<!-- eslint-enable svelte/no-navigation-without-resolve -->
			{m.shared_download()}
		</a>
		<span class="text-sm text-muted-foreground">{m.shared_download_hint()}</span>
	</footer>
</article>
