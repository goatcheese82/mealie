<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { fetchHealth, type Health } from '#lib/api/health.js';
	import { m } from '#lib/paraglide/messages.js';

	let health = $state<Health | null>(null);

	$effect(() => {
		void fetchHealth(api).then((h) => (health = h));
	});
</script>

<svelte:head>
	<title>{m.app_name()}</title>
</svelte:head>

<main class="mx-auto flex min-h-svh max-w-xl flex-col justify-center gap-6 p-6">
	<div>
		<h1 class="text-4xl font-semibold tracking-tight">{m.app_name()}</h1>
		<p class="mt-2 text-muted-foreground">{m.home_tagline()}</p>
	</div>

	<section class="rounded-lg border bg-card p-4 text-card-foreground">
		<h2 class="text-sm font-medium text-muted-foreground">{m.status_label()}</h2>
		<p class="mt-1" aria-live="polite">
			{#if health === null}
				{m.status_checking()}
			{:else if health.state === 'ok'}
				{m.status_ok({ version: health.version })}
			{:else}
				<span class="text-destructive">{m.status_error()}</span>
			{/if}
		</p>
	</section>
</main>
