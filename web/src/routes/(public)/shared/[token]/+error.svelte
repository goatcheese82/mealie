<script lang="ts">
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';
</script>

<svelte:head>
	<title>{m.app_name()}</title>
	<meta name="robots" content="noindex" />
</svelte:head>

{#if page.status === 404}
	<h1 class="text-3xl font-semibold tracking-tight">{m.shared_not_found_title()}</h1>
	<p class="max-w-prose text-muted-foreground">{m.shared_not_found_text()}</p>
{:else}
	<h1 class="text-3xl font-semibold tracking-tight">{m.error_generic()}</h1>
{/if}
