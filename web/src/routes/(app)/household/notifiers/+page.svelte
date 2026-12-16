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
	import { eventSummary, groupEvents } from '#lib/integrations/events.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { PageProps } from './$types';

	type Notifier = components['schemas']['NotifierOut'];

	const servicesDoc = 'https://shoutrrr.nickfedor.com/latest/services/overview/';

	let { data }: PageProps = $props();
	const canManage = $derived(data.user.permissions.admin || data.user.permissions.manageHousehold);

	let notifiers = $state<Notifier[]>([]);
	let eventTypes = $state<string[]>([]);
	let services = $state<string[]>([]);
	let loaded = $state(false);
	let error = $state('');
	// The result of "Send a test", for one notifier.
	let tested = $state<{ id: string; tone: 'error' | 'success'; text: string } | null>(null);
	let testing = $state('');

	// The form. `editing` is the id of the notifier that it changes, or "new".
	let editing = $state('');
	let name = $state('');
	let url = $state('');
	let enabled = $state(true);
	let events = $state<string[]>([]);
	let busy = $state(false);
	let formError = $state('');

	const groups = $derived(groupEvents(eventTypes));

	const when = (iso: string) =>
		new Date(iso).toLocaleString(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });

	/** Says in a sentence why a message did not reach the service. */
	function problemText(problem: string, detail: string): string {
		if (problem === 'blocked') return m.send_problem_blocked();
		return detail ? m.notifiers_problem_failed_detail({ detail }) : m.notifiers_problem_failed();
	}

	async function load() {
		const result = await api.GET('/api/v1/notifiers').catch(() => undefined);
		if (result?.data) {
			notifiers = result.data.items;
			eventTypes = result.data.eventTypes;
			services = result.data.services;
			loaded = true;
		} else error = problemMessage(result?.error, m.notifiers_load_failed());
	}
	$effect(() => {
		if (canManage) void load();
	});

	function open(notifier?: Notifier) {
		editing = notifier?.id ?? 'new';
		name = notifier?.name ?? '';
		url = '';
		enabled = notifier?.enabled ?? true;
		events = notifier ? [...notifier.events] : [...eventTypes];
		formError = '';
	}

	function toggle(type: string, on: boolean) {
		events = on ? [...events.filter((t) => t !== type), type] : events.filter((t) => t !== type);
		formError = '';
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		const old = notifiers.find((n) => n.id === editing);
		if (!name.trim()) {
			formError = m.notifiers_error_name();
			return;
		}
		if (!old && !url.trim()) {
			formError = m.notifiers_error_url();
			return;
		}
		const body = {
			name: name.trim(),
			url: url.trim() || undefined,
			enabled,
			// In the order of the server's list.
			events: eventTypes.filter((t) => events.includes(t))
		};
		busy = true;
		formError = '';
		const result = await (
			old
				? api.PUT('/api/v1/notifiers/{id}', { params: { path: { id: old.id } }, body })
				: api.POST('/api/v1/notifiers', { body })
		).catch(() => undefined);
		busy = false;
		if (!result?.data) {
			formError = problemMessage(result?.error, m.error_generic());
			return;
		}
		editing = '';
		url = '';
		tested = null;
		await load();
	}

	async function remove(notifier: Notifier) {
		error = '';
		const result = await api
			.DELETE('/api/v1/notifiers/{id}', { params: { path: { id: notifier.id } } })
			.catch(() => undefined);
		// 404: another person removed it.
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
		}
		if (editing === notifier.id) editing = '';
		await load();
	}

	async function test(notifier: Notifier) {
		if (testing) return;
		testing = notifier.id;
		tested = null;
		const r = await api
			.POST('/api/v1/notifiers/{id}/test', { params: { path: { id: notifier.id } } })
			.catch(() => undefined);
		testing = '';
		if (!r?.data) {
			tested = {
				id: notifier.id,
				tone: 'error',
				text: problemMessage(r?.error, m.error_generic())
			};
		} else if (r.data.ok) {
			tested = { id: notifier.id, tone: 'success', text: m.notifiers_test_ok() };
		} else {
			tested = {
				id: notifier.id,
				tone: 'error',
				text: m.notifiers_test_failed({ problem: problemText(r.data.problem, r.data.detail) })
			};
		}
	}
</script>

<svelte:head><title>{m.notifiers_title()} · {m.app_name()}</title></svelte:head>

{#snippet form(old: Notifier | undefined)}
	<!-- A change in the form takes an old error away. -->
	<form
		class="grid gap-4 rounded-lg border bg-muted/30 p-4"
		onsubmit={save}
		oninput={() => (formError = '')}
		novalidate
	>
		<Field label={m.data_name()} bind:value={name} maxlength={100} />
		<div class="grid gap-1.5">
			<Field
				label={m.notifiers_url()}
				bind:value={url}
				maxlength={2000}
				autocomplete="off"
				spellcheck={false}
				placeholder={old ? m.notifiers_url_keep_placeholder() : 'ntfy://ntfy.sh/kitchen'}
				hint={old ? m.notifiers_url_keep_hint() : m.notifiers_url_hint()}
			/>
			<p class="text-xs text-muted-foreground">
				<a
					href={servicesDoc}
					target="_blank"
					rel="noopener noreferrer"
					class="text-primary underline-offset-4 hover:underline"
				>
					{m.notifiers_services_link()}
				</a>
				{m.notifiers_services_here({ services: services.join(', ') })}
			</p>
		</div>
		<Checkbox label={m.notifiers_enabled()} bind:checked={enabled} />
		<fieldset class="grid gap-3">
			<legend class="text-sm font-medium">{m.notifiers_events()}</legend>
			<div class="flex flex-wrap gap-2">
				<Button variant="outline" size="sm" onclick={() => (events = [...eventTypes])}>
					{m.notifiers_choose_all()}
				</Button>
				<Button variant="outline" size="sm" onclick={() => (events = [])}>
					{m.notifiers_choose_none()}
				</Button>
			</div>
			<div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
				{#each groups as group (group.key)}
					<fieldset class="grid content-start gap-1.5 rounded-md border p-3">
						<legend class="px-1 text-sm font-medium">{group.label}</legend>
						{#each group.events as choice (choice.type)}
							<label class="flex items-center gap-2 text-sm">
								<input
									type="checkbox"
									class="size-4 accent-primary"
									checked={events.includes(choice.type)}
									onchange={(e: Event & { currentTarget: HTMLInputElement }) =>
										toggle(choice.type, e.currentTarget.checked)}
								/>
								{choice.label}
							</label>
						{/each}
					</fieldset>
				{/each}
			</div>
		</fieldset>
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
	<h1 class="mt-2 text-3xl font-semibold tracking-tight">{m.notifiers_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.notifiers_intro()}</p>
</div>

{#if !canManage}
	<Alert>{m.notifiers_no_permission()}</Alert>
{:else}
	{#if loaded}
		<div>
			<Button onclick={() => open()} aria-expanded={editing === 'new'}>{m.notifiers_add()}</Button>
		</div>
	{/if}

	{#if error}<Alert tone="error">{error}</Alert>{/if}

	{#if editing === 'new'}
		{@render form(undefined)}
	{/if}

	{#if loaded}
		<Card title={m.notifiers_list_title()}>
			{#if notifiers.length === 0}
				<p class="text-sm text-muted-foreground">{m.notifiers_empty()}</p>
			{:else}
				<ul class="grid gap-3">
					{#each notifiers as notifier (notifier.id)}
						<li class="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0">
							<div class="flex flex-wrap items-start gap-x-3 gap-y-2">
								<div class="grid min-w-0 flex-1 basis-56 gap-0.5">
									<p class="font-medium break-words">
										{notifier.name}
										{#if !notifier.enabled}
											<span class="ml-1 rounded-full bg-secondary px-2 py-0.5 text-xs font-normal">
												{m.notifiers_off_badge()}
											</span>
										{/if}
									</p>
									<p class="text-sm">{m.notifiers_service({ service: notifier.service })}</p>
									<p class="text-sm text-muted-foreground">
										{eventSummary(notifier.events, eventTypes)}
									</p>
									{#if !notifier.lastSentAt}
										<p class="text-sm text-muted-foreground">{m.notifiers_never_sent()}</p>
									{:else if notifier.lastProblem === ''}
										<p class="text-sm text-muted-foreground">
											{m.notifiers_last_ok({ when: when(notifier.lastSentAt) })}
										</p>
									{:else}
										<p class="text-sm break-words text-destructive">
											{m.notifiers_last_failed({
												when: when(notifier.lastSentAt),
												problem: problemText(notifier.lastProblem, notifier.lastDetail)
											})}
										</p>
									{/if}
								</div>
								<div class="flex flex-wrap items-center gap-2">
									<Button
										variant="outline"
										size="sm"
										disabled={testing !== ''}
										aria-label={m.notifiers_test_named({ name: notifier.name })}
										onclick={() => test(notifier)}
									>
										{m.notifiers_test()}
									</Button>
									<RowActions
										name={notifier.name}
										onedit={() => open(notifier)}
										ondelete={() => remove(notifier)}
									/>
								</div>
							</div>
							{#if tested?.id === notifier.id}
								<Alert tone={tested.tone}>{tested.text}</Alert>
							{/if}
							{#if editing === notifier.id}
								{@render form(notifier)}
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</Card>
	{:else if !error}
		<p class="text-sm text-muted-foreground" role="status">{m.notifiers_loading()}</p>
	{/if}
{/if}
