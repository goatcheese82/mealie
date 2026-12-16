<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import CopyField from '#lib/components/ui/copy-field.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { m } from '#lib/paraglide/messages.js';

	type Token = components['schemas']['APITokenOut'];

	let tokens = $state<Token[]>([]);
	let name = $state('');
	let created = $state('');
	let error = $state('');

	const fmt = (d: string) => new Date(d).toLocaleString(getLocale());

	async function refresh() {
		const { data } = await api.GET('/api/v1/me/tokens');
		tokens = data ?? [];
	}

	$effect(() => {
		void refresh();
	});

	async function create(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		const { data, error: err } = await api.POST('/api/v1/me/tokens', { body: { name } });
		if (!data) {
			error = problemMessage(err, m.error_generic());
			return;
		}
		created = data.token;
		name = '';
		await refresh();
	}

	async function remove(id: string) {
		await api.DELETE('/api/v1/me/tokens/{id}', { params: { path: { id } } });
		await refresh();
	}
</script>

<svelte:head><title>{m.tokens_title()} · {m.app_name()}</title></svelte:head>

<h1 class="text-3xl font-semibold tracking-tight">{m.tokens_title()}</h1>

<Card title={m.tokens_create()} description={m.tokens_description()}>
	<form class="grid max-w-md gap-4" onsubmit={create}>
		{#if error}<Alert tone="error">{error}</Alert>{/if}
		<Field label={m.tokens_name()} bind:value={name} maxlength={64} required />
		<Button type="submit" class="justify-self-start">{m.tokens_create()}</Button>
		{#if created}
			<Alert tone="success">{m.tokens_new()}</Alert>
			<CopyField label={m.tokens_title()} value={created} />
		{/if}
	</form>
</Card>

<Card title={m.tokens_title()}>
	{#if tokens.length === 0}
		<p class="text-sm text-muted-foreground">{m.tokens_empty()}</p>
	{:else}
		<ul class="divide-y">
			{#each tokens as t (t.id)}
				<li class="flex items-center gap-4 py-3">
					<div class="min-w-0 flex-1">
						<p class="font-medium">{t.name}</p>
						<p class="text-xs text-muted-foreground">
							{t.lastUsedAt
								? m.tokens_last_used({ date: fmt(t.lastUsedAt) })
								: m.tokens_never_used()}
						</p>
					</div>
					<Button variant="outline" size="sm" onclick={() => remove(t.id)}>
						{m.tokens_delete()}
					</Button>
				</li>
			{/each}
		</ul>
	{/if}
</Card>
