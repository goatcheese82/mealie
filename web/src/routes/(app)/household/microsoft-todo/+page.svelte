<script lang="ts">
	import { replaceState } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import CopyField from '#lib/components/ui/copy-field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import {
		connectErrorText,
		freeTodoLists,
		linkProblemText,
		type TodoLink,
		type TodoList
	} from '#lib/integrations/microsoft-todo.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { PageProps } from './$types';

	type Status = components['schemas']['TodoStatusOut'];
	type ShoppingList = components['schemas']['ShoppingListSummaryOut'];

	// The sign-in at Microsoft is a page of its own, so the browser leaves
	// the app for it. This address of the server starts it.
	const connectUrl = '/api/v1/microsoft-todo/connect';

	let { data }: PageProps = $props();
	const canManage = $derived(data.user.permissions.admin || data.user.permissions.manageHousehold);

	let status = $state<Status | null>(null);
	let shoppingLists = $state<ShoppingList[]>([]);
	let todoLists = $state<TodoList[]>([]);
	let todoListsFailed = $state(false);
	let error = $state('');
	// What the sign-in at Microsoft ended with. The server sends the browser
	// back with it in the address.
	let connected = $state(false);
	let connectError = $state('');

	let confirmDisconnect = $state(false);
	let confirmUnlink = $state('');
	let syncing = $state('');
	let busy = $state(false);
	let formError = $state('');
	let listId = $state('');
	// Empty: the server makes a new list in Microsoft To Do.
	let todoListId = $state('');

	const account = $derived(status?.account);
	const usable = $derived(!!account && account.problem === '');
	const links = $derived(status?.items ?? []);
	const freeLists = $derived(shoppingLists.filter((l) => !links.some((k) => k.listId === l.id)));
	const freeTodo = $derived(freeTodoLists(todoLists));

	const when = (iso: string) =>
		new Date(iso).toLocaleString(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });

	async function loadStatus() {
		const result = await api.GET('/api/v1/microsoft-todo').catch(() => undefined);
		if (result?.data) status = result.data;
		else error = problemMessage(result?.error, m.mstodo_load_failed());
	}

	async function loadLists() {
		const [mine, theirs] = await Promise.all([
			api.GET('/api/v1/shopping-lists').catch(() => undefined),
			api.GET('/api/v1/microsoft-todo/lists').catch(() => undefined)
		]);
		if (mine?.data) shoppingLists = mine.data.items;
		todoLists = theirs?.data?.items ?? [];
		// Without the lists of Microsoft, a link to a new list still works.
		todoListsFailed = !theirs?.data;
	}

	async function load() {
		await loadStatus();
		if (status?.account && status.account.problem === '') await loadLists();
	}

	$effect(() => {
		if (!canManage) return;
		const query = page.url.searchParams;
		if (query.has('connected') || query.has('error')) {
			connected = query.has('connected');
			connectError = connectErrorText(query.get('error'));
			// A reload of the page does not show the old result again.
			void replaceState(resolve('/(app)/household/microsoft-todo'), {});
		}
		void load();
	});

	// A new link gets its first check within some seconds, and a check that
	// failed runs again. The page asks for the state until each link has one.
	$effect(() => {
		if (!links.some((l) => !l.syncedAt && l.problem === '')) return;
		const timer = setTimeout(() => void loadStatus(), 3000);
		return () => clearTimeout(timer);
	});

	// Keep the choice of the form on a list that has no link.
	$effect(() => {
		if (!freeLists.some((l) => l.id === listId)) listId = freeLists[0]?.id ?? '';
	});
	$effect(() => {
		if (todoListId && !freeTodo.some((l) => l.id === todoListId)) todoListId = '';
	});

	async function disconnect() {
		if (busy) return;
		busy = true;
		error = '';
		const result = await api.DELETE('/api/v1/microsoft-todo/account').catch(() => undefined);
		busy = false;
		confirmDisconnect = false;
		// 404: another person took the account away.
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
		}
		connected = false;
		todoLists = [];
		await load();
	}

	async function addLink(e: SubmitEvent) {
		e.preventDefault();
		if (busy || !listId) return;
		busy = true;
		formError = '';
		const result = await api
			.POST('/api/v1/microsoft-todo/links', {
				body: { listId, ...(todoListId ? { todoListId } : {}) }
			})
			.catch(() => undefined);
		busy = false;
		if (!result?.data) {
			formError = problemMessage(result?.error, m.error_generic());
			// The answer can mean that the sign-in ended.
			await loadStatus();
			return;
		}
		todoListId = '';
		await load();
	}

	async function unlink(link: TodoLink) {
		error = '';
		const result = await api
			.DELETE('/api/v1/microsoft-todo/links/{id}', { params: { path: { id: link.id } } })
			.catch(() => undefined);
		confirmUnlink = '';
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
		}
		await load();
	}

	async function sync(link: TodoLink) {
		if (syncing) return;
		syncing = link.id;
		error = '';
		const result = await api
			.POST('/api/v1/microsoft-todo/links/{id}/sync', { params: { path: { id: link.id } } })
			.catch(() => undefined);
		syncing = '';
		if (!result?.data) error = problemMessage(result?.error, m.error_generic());
		await loadStatus();
	}
</script>

<svelte:head><title>{m.mstodo_title()} · {m.app_name()}</title></svelte:head>

<div>
	<p class="text-sm">
		<a href={resolve('/(app)/household')} class="text-link underline-offset-4 hover:underline">
			{m.integrations_back()}
		</a>
	</p>
	<h1 class="mt-2 text-3xl font-semibold tracking-tight">{m.mstodo_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.mstodo_intro()}</p>
</div>

{#if !canManage}
	<Alert>{m.mstodo_no_permission()}</Alert>
{:else}
	{#if connectError}<Alert tone="error">{connectError}</Alert>{/if}
	{#if connected && usable}<Alert tone="success">{m.mstodo_connected()}</Alert>{/if}
	{#if error}<Alert tone="error">{error}</Alert>{/if}

	{#if !status}
		{#if !error}
			<p class="text-sm text-muted-foreground" role="status">{m.mstodo_loading()}</p>
		{/if}
	{:else if !status.enabled}
		<Card title={m.mstodo_off_title()}>
			<div class="grid gap-4">
				<p class="text-sm">{m.mstodo_off_text()}</p>
				<CopyField label={m.mstodo_redirect()} value={status.redirectUri} />
			</div>
		</Card>
	{:else}
		<Card title={m.mstodo_account_title()}>
			<div class="grid gap-3">
				{#if !account}
					<p class="text-sm">{m.mstodo_account_none()}</p>
					<div>
						<!-- The server starts the sign-in. It is not a page of the app. -->
						<!-- eslint-disable svelte/no-navigation-without-resolve -->
						<a href={connectUrl} class={buttonVariants()} data-sveltekit-reload>
							<!-- eslint-enable svelte/no-navigation-without-resolve -->
							{m.mstodo_connect()}
						</a>
					</div>
					<p class="text-sm text-muted-foreground">{m.mstodo_connect_hint()}</p>
				{:else}
					<p class="text-sm [overflow-wrap:anywhere]">
						{m.mstodo_account_name({ name: account.name })}
					</p>
					{#if account.problem !== ''}
						<Alert tone="error">{m.mstodo_sign_in_again_text()}</Alert>
					{/if}
					{#if confirmDisconnect}
						<p class="text-sm">{m.mstodo_disconnect_confirm()}</p>
						<div class="flex flex-wrap gap-2">
							<Button variant="destructive" disabled={busy} onclick={disconnect}>
								{m.mstodo_disconnect()}
							</Button>
							<Button variant="outline" onclick={() => (confirmDisconnect = false)}>
								{m.cancel()}
							</Button>
						</div>
					{:else}
						<div class="flex flex-wrap gap-2">
							{#if account.problem !== ''}
								<!-- eslint-disable svelte/no-navigation-without-resolve -->
								<a href={connectUrl} class={buttonVariants()} data-sveltekit-reload>
									<!-- eslint-enable svelte/no-navigation-without-resolve -->
									{m.mstodo_sign_in_again()}
								</a>
							{/if}
							<Button variant="outline" onclick={() => (confirmDisconnect = true)}>
								{m.mstodo_disconnect()}
							</Button>
						</div>
					{/if}
				{/if}
			</div>
		</Card>

		{#if account}
			<Card title={m.mstodo_links_title()}>
				{#if links.length === 0}
					<p class="text-sm text-muted-foreground">{m.mstodo_links_empty()}</p>
				{:else}
					<ul class="grid gap-3">
						{#each links as link (link.id)}
							{@const problem = linkProblemText(link)}
							<li class="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0">
								<div class="flex flex-wrap items-start gap-x-3 gap-y-2">
									<div class="grid min-w-0 flex-1 basis-56 gap-0.5">
										<p class="font-medium break-words">
											{m.mstodo_link_names({ list: link.listName, todoList: link.todoListName })}
										</p>
										{#if problem}
											<p class="text-sm [overflow-wrap:anywhere] text-destructive">{problem}</p>
										{/if}
										<p class="text-sm text-muted-foreground">
											{link.syncedAt
												? m.mstodo_synced({ when: when(link.syncedAt) })
												: m.mstodo_never_synced()}
											{link.push ? m.mstodo_push_on() : m.mstodo_push_off()}
										</p>
										<p class="text-sm">
											<a
												href={resolve('/(app)/shopping/[id]', { id: link.listId })}
												class="text-link underline-offset-4 hover:underline"
											>
												{m.mstodo_open_list({ name: link.listName })}
											</a>
										</p>
									</div>
									<div class="flex flex-wrap items-center gap-2">
										{#if confirmUnlink === link.id}
											<span class="text-sm">
												{m.mstodo_unlink_confirm({ name: link.listName })}
											</span>
											<Button variant="destructive" size="sm" onclick={() => unlink(link)}>
												{m.mstodo_unlink()}
											</Button>
											<Button variant="outline" size="sm" onclick={() => (confirmUnlink = '')}>
												{m.cancel()}
											</Button>
										{:else}
											{#if usable && link.problem !== 'list_gone'}
												<Button
													variant="outline"
													size="sm"
													disabled={syncing !== ''}
													aria-label={m.mstodo_sync_named({ name: link.listName })}
													onclick={() => sync(link)}
												>
													{syncing === link.id ? m.mstodo_syncing() : m.mstodo_sync()}
												</Button>
											{/if}
											<Button
												variant="outline"
												size="sm"
												aria-label={m.mstodo_unlink_named({ name: link.listName })}
												onclick={() => (confirmUnlink = link.id)}
											>
												{m.mstodo_unlink()}
											</Button>
										{/if}
									</div>
								</div>
							</li>
						{/each}
					</ul>
				{/if}
			</Card>
		{/if}

		{#if usable}
			<Card title={m.mstodo_add_title()} description={m.mstodo_add_hint()}>
				{#if shoppingLists.length === 0}
					<p class="text-sm text-muted-foreground">
						{m.mstodo_no_lists()}
						<a
							href={resolve('/(app)/shopping')}
							class="text-link underline-offset-4 hover:underline"
						>
							{m.shopping_title()}
						</a>
					</p>
				{:else if freeLists.length === 0}
					<p class="text-sm text-muted-foreground">{m.mstodo_all_linked()}</p>
				{:else}
					<form class="grid gap-4" onsubmit={addLink} novalidate>
						<div class="grid gap-4 sm:grid-cols-2">
							<Select label={m.mstodo_field_list()} bind:value={listId}>
								{#each freeLists as list (list.id)}
									<option value={list.id}>{list.name}</option>
								{/each}
							</Select>
							<Select label={m.mstodo_field_todo_list()} bind:value={todoListId}>
								<option value="">{m.mstodo_new_list()}</option>
								{#each freeTodo as list (list.id)}
									<option value={list.id}>
										{list.shared ? m.mstodo_shared_list({ name: list.name }) : list.name}
									</option>
								{/each}
							</Select>
						</div>
						{#if todoListsFailed}<Alert>{m.mstodo_lists_failed()}</Alert>{/if}
						{#if formError}<Alert tone="error">{formError}</Alert>{/if}
						<div>
							<Button type="submit" disabled={busy}>{m.mstodo_add()}</Button>
						</div>
						<p class="text-sm text-muted-foreground">{m.mstodo_ha_note()}</p>
					</form>
				{/if}
			</Card>
		{/if}
	{/if}
{/if}
