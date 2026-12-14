<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import RowActions from '#lib/data/RowActions.svelte';
	import { problemText } from '#lib/integrations/send-result.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { PageProps } from './$types';

	type Webhook = components['schemas']['WebhookOut'];

	let { data }: PageProps = $props();
	const canManage = $derived(data.user.permissions.admin || data.user.permissions.manageHousehold);

	let hooks = $state<Webhook[]>([]);
	let timeZone = $state('');
	let loaded = $state(false);
	let error = $state('');
	// The result of "Send a test", for one webhook.
	let tested = $state<{ id: string; tone: 'error' | 'success'; text: string } | null>(null);
	let testing = $state('');

	// The form. `editing` is the id of the webhook that it changes, or "new".
	let editing = $state('');
	let name = $state('');
	let url = $state('');
	let time = $state('07:00');
	let enabled = $state(true);
	let busy = $state(false);
	let formError = $state('');

	const when = (iso: string) =>
		new Date(iso).toLocaleString(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });

	async function load() {
		const result = await api.GET('/api/v1/webhooks').catch(() => undefined);
		if (result?.data) {
			hooks = result.data.items;
			timeZone = result.data.timeZone;
			loaded = true;
		} else error = problemMessage(result?.error, m.webhooks_load_failed());
	}
	$effect(() => {
		if (canManage) void load();
	});

	function open(hook?: Webhook) {
		editing = hook?.id ?? 'new';
		name = hook?.name ?? '';
		url = hook?.url ?? '';
		time = hook?.time ?? '07:00';
		enabled = hook?.enabled ?? true;
		formError = '';
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (!name.trim()) {
			formError = m.webhooks_error_name();
			return;
		}
		if (!/^https?:\/\/\S+$/i.test(url.trim())) {
			formError = m.actions_error_url();
			return;
		}
		if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(time)) {
			formError = m.webhooks_error_time();
			return;
		}
		const old = hooks.find((h) => h.id === editing);
		const body = { name: name.trim(), url: url.trim(), time, enabled };
		busy = true;
		formError = '';
		const result = await (
			old
				? api.PUT('/api/v1/webhooks/{id}', { params: { path: { id: old.id } }, body })
				: api.POST('/api/v1/webhooks', { body })
		).catch(() => undefined);
		busy = false;
		if (!result?.data) {
			formError = problemMessage(result?.error, m.error_generic());
			return;
		}
		editing = '';
		tested = null;
		await load();
	}

	async function remove(hook: Webhook) {
		error = '';
		const result = await api
			.DELETE('/api/v1/webhooks/{id}', { params: { path: { id: hook.id } } })
			.catch(() => undefined);
		// 404: another person removed it.
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
		}
		if (editing === hook.id) editing = '';
		await load();
	}

	async function test(hook: Webhook) {
		if (testing) return;
		testing = hook.id;
		tested = null;
		const r = await api
			.POST('/api/v1/webhooks/{id}/test', { params: { path: { id: hook.id } } })
			.catch(() => undefined);
		testing = '';
		if (!r?.data) {
			tested = { id: hook.id, tone: 'error', text: problemMessage(r?.error, m.error_generic()) };
		} else if (r.data.ok) {
			tested = { id: hook.id, tone: 'success', text: m.webhooks_test_ok() };
		} else {
			tested = {
				id: hook.id,
				tone: 'error',
				text: m.webhooks_test_failed({ problem: problemText(r.data.problem, r.data.status) })
			};
		}
	}
</script>

<svelte:head><title>{m.webhooks_title()} · {m.app_name()}</title></svelte:head>

{#snippet form()}
	<!-- A change in the form takes an old error away. -->
	<form
		class="grid gap-4 rounded-lg border bg-muted/30 p-4"
		onsubmit={save}
		oninput={() => (formError = '')}
		novalidate
	>
		<Field label={m.data_name()} bind:value={name} maxlength={100} />
		<Field
			label={m.actions_field_url()}
			bind:value={url}
			type="url"
			inputmode="url"
			maxlength={2000}
			placeholder="https://"
			hint={m.webhooks_url_hint()}
		/>
		<Field
			label={m.webhooks_time()}
			bind:value={time}
			type="time"
			class="max-w-40"
			hint={m.webhooks_time_hint({ zone: timeZone })}
		/>
		<Checkbox label={m.webhooks_enabled()} bind:checked={enabled} />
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
	<h1 class="mt-2 text-3xl font-semibold tracking-tight">{m.webhooks_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.webhooks_intro()}</p>
</div>

{#if !canManage}
	<Alert>{m.webhooks_no_permission()}</Alert>
{:else}
	{#if loaded}
		<div>
			<Button onclick={() => open()} aria-expanded={editing === 'new'}>{m.webhooks_add()}</Button>
		</div>
	{/if}

	{#if error}<Alert tone="error">{error}</Alert>{/if}

	{#if editing === 'new'}
		{@render form()}
	{/if}

	{#if loaded}
		<Card title={m.webhooks_list_title()} description={m.webhooks_zone({ zone: timeZone })}>
			{#if hooks.length === 0}
				<p class="text-sm text-muted-foreground">{m.webhooks_empty()}</p>
			{:else}
				<ul class="grid gap-3">
					{#each hooks as hook (hook.id)}
						<li class="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0">
							<div class="flex flex-wrap items-start gap-x-3 gap-y-2">
								<div class="grid min-w-0 flex-1 basis-56 gap-0.5">
									<p class="font-medium break-words">
										{hook.name}
										{#if !hook.enabled}
											<span class="ml-1 rounded-full bg-secondary px-2 py-0.5 text-xs font-normal">
												{m.webhooks_off_badge()}
											</span>
										{/if}
									</p>
									<p class="text-sm">{m.webhooks_each_day({ time: hook.time })}</p>
									<p class="font-mono text-xs [overflow-wrap:anywhere] text-muted-foreground">
										{hook.url}
									</p>
									{#if !hook.lastSentAt}
										<p class="text-sm text-muted-foreground">{m.webhooks_never_sent()}</p>
									{:else if hook.lastProblem === ''}
										<p class="text-sm text-muted-foreground">
											{m.webhooks_last_ok({ when: when(hook.lastSentAt) })}
										</p>
									{:else}
										<p class="text-sm text-destructive">
											{m.webhooks_last_failed({
												when: when(hook.lastSentAt),
												problem: problemText(hook.lastProblem, hook.lastStatus)
											})}
										</p>
									{/if}
								</div>
								<div class="flex flex-wrap items-center gap-2">
									<Button
										variant="outline"
										size="sm"
										disabled={testing !== ''}
										aria-label={m.webhooks_test_named({ name: hook.name })}
										onclick={() => test(hook)}
									>
										{m.webhooks_test()}
									</Button>
									<RowActions
										name={hook.name}
										onedit={() => open(hook)}
										ondelete={() => remove(hook)}
									/>
								</div>
							</div>
							{#if tested?.id === hook.id}
								<Alert tone={tested.tone}>{tested.text}</Alert>
							{/if}
							{#if editing === hook.id}
								{@render form()}
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</Card>
	{:else if !error}
		<p class="text-sm text-muted-foreground" role="status">{m.webhooks_loading()}</p>
	{/if}
{/if}
