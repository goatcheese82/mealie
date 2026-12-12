<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { fetchHealth, type Health } from '#lib/api/health.js';
	import Card from '#lib/components/ui/card.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	let health = $state<Health | null>(null);

	$effect(() => {
		void fetchHealth(api).then((h) => (health = h));
	});
</script>

<svelte:head>
	<title>{m.app_name()}</title>
</svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">
		{m.home_welcome({ name: data.user.fullName || data.user.username })}
	</h1>
	<p class="mt-2 text-muted-foreground">{m.home_next()}</p>
</div>

<Card title={m.status_label()}>
	<p aria-live="polite">
		{#if health === null}
			{m.status_checking()}
		{:else if health.state === 'ok'}
			{m.status_ok({ version: health.version })}
		{:else}
			<span class="text-destructive">{m.status_error()}</span>
		{/if}
	</p>
</Card>
