<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import RowActions from '#lib/data/RowActions.svelte';
	import { ACTION_FIELDS, SHARE_LINK_FIELD } from '#lib/integrations/action-url.js';
	import { m } from '#lib/paraglide/messages.js';

	type Action = components['schemas']['RecipeActionOut'];

	let actions = $state<Action[]>([]);
	let canEdit = $state(false);
	let loaded = $state(false);
	let error = $state('');

	// The form. `editing` is the id of the action that it changes, or "new".
	let editing = $state('');
	let title = $state('');
	let kind = $state('link');
	let url = $state('');
	let busy = $state(false);
	let formError = $state('');

	async function load() {
		const result = await api.GET('/api/v1/recipe-actions').catch(() => undefined);
		if (result?.data) {
			actions = result.data.items;
			canEdit = result.data.canEdit;
			loaded = true;
		} else error = problemMessage(result?.error, m.actions_load_failed());
	}
	void load();

	function open(action?: Action) {
		editing = action?.id ?? 'new';
		title = action?.title ?? '';
		kind = action?.kind ?? 'link';
		url = action?.url ?? '';
		formError = '';
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (!title.trim()) {
			formError = m.actions_error_title();
			return;
		}
		if (!/^https?:\/\/\S+$/i.test(url.trim())) {
			formError = m.actions_error_url();
			return;
		}
		const old = actions.find((a) => a.id === editing);
		const body = {
			title: title.trim(),
			kind: kind === 'post' ? 'post' : 'link',
			url: url.trim()
		} as const;
		busy = true;
		formError = '';
		const result = await (
			old
				? api.PUT('/api/v1/recipe-actions/{id}', { params: { path: { id: old.id } }, body })
				: api.POST('/api/v1/recipe-actions', { body })
		).catch(() => undefined);
		busy = false;
		if (!result?.data) {
			formError = problemMessage(result?.error, m.error_generic());
			return;
		}
		editing = '';
		await load();
	}

	async function remove(action: Action) {
		error = '';
		const result = await api
			.DELETE('/api/v1/recipe-actions/{id}', { params: { path: { id: action.id } } })
			.catch(() => undefined);
		// 404: another person removed it.
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
		}
		if (editing === action.id) editing = '';
		await load();
	}
</script>

<svelte:head><title>{m.actions_page_title()} · {m.app_name()}</title></svelte:head>

{#snippet form()}
	<!-- A change in the form takes an old error away. -->
	<form
		class="grid gap-4 rounded-lg border bg-muted/30 p-4"
		onsubmit={save}
		oninput={() => (formError = '')}
		novalidate
	>
		<Field label={m.actions_field_title()} bind:value={title} maxlength={100} />
		<Select label={m.actions_field_kind()} bind:value={kind}>
			<option value="link">{m.actions_kind_link()}</option>
			<option value="post">{m.actions_kind_post()}</option>
		</Select>
		<Field
			label={m.actions_field_url()}
			bind:value={url}
			type="url"
			inputmode="url"
			maxlength={2000}
			placeholder="https://"
		/>
		{#if kind === 'post'}
			<p class="text-sm text-muted-foreground">{m.actions_post_hint()}</p>
		{:else}
			<div class="grid gap-1 text-sm text-muted-foreground">
				<p>{m.actions_link_hint()}</p>
				<ul class="flex flex-wrap gap-x-3 gap-y-1 font-mono text-xs">
					{#each ACTION_FIELDS as field (field)}
						<li>{field}</li>
					{/each}
				</ul>
				<p>{m.actions_share_field_hint()}</p>
				<p class="font-mono text-xs [overflow-wrap:anywhere]">{SHARE_LINK_FIELD}</p>
			</div>
		{/if}
		{#if formError}<Alert tone="error">{formError}</Alert>{/if}
		<div class="flex flex-wrap gap-2">
			<Button type="submit" disabled={busy}>{m.data_save()}</Button>
			<Button variant="outline" onclick={() => (editing = '')}>{m.cancel()}</Button>
		</div>
	</form>
{/snippet}

<div>
	<p class="text-sm">
		<a href={resolve('/(app)/household')} class="text-primary underline-offset-4 hover:underline">
			{m.integrations_back()}
		</a>
	</p>
	<h1 class="mt-2 text-3xl font-semibold tracking-tight">{m.actions_page_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.actions_page_intro()}</p>
</div>

{#if loaded && canEdit}
	<div>
		<Button onclick={() => open()} aria-expanded={editing === 'new'}>{m.actions_add()}</Button>
	</div>
{/if}

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if editing === 'new'}
	{@render form()}
{/if}

{#if loaded}
	<Card title={m.actions_list_title()}>
		{#if actions.length === 0}
			<p class="text-sm text-muted-foreground">
				{canEdit ? m.actions_empty() : m.actions_empty_reader()}
			</p>
		{:else}
			{#if !canEdit}
				<p class="mb-3 text-sm text-muted-foreground">{m.actions_reader_hint()}</p>
			{/if}
			<ul class="grid gap-3">
				{#each actions as action (action.id)}
					<li class="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0">
						<div class="flex flex-wrap items-start gap-x-3 gap-y-2">
							<div class="min-w-0 flex-1 basis-56">
								<p class="font-medium break-words">
									{action.title}
									<span class="ml-1 rounded-full bg-secondary px-2 py-0.5 text-xs font-normal">
										{action.kind === 'post' ? m.actions_badge_post() : m.actions_badge_link()}
									</span>
								</p>
								<p class="font-mono text-xs [overflow-wrap:anywhere] text-muted-foreground">
									{action.url}
								</p>
							</div>
							{#if canEdit}
								<div class="flex flex-wrap items-center gap-2">
									<RowActions
										name={action.title}
										onedit={() => open(action)}
										ondelete={() => remove(action)}
									/>
								</div>
							{/if}
						</div>
						{#if editing === action.id}
							{@render form()}
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</Card>
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.actions_loading()}</p>
{/if}
