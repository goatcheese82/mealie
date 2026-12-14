<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import RowActions from '#lib/data/RowActions.svelte';
	import { m } from '#lib/paraglide/messages.js';

	type Summary = components['schemas']['ShoppingListSummaryOut'];

	let lists = $state<Summary[]>([]);
	let loaded = $state(false);
	let error = $state('');

	let name = $state('');
	let busy = $state(false);
	let formError = $state('');

	// The list with an open form for its name.
	let renaming = $state('');
	let newName = $state('');
	let renameError = $state('');

	async function load() {
		const result = await api.GET('/api/v1/shopping-lists').catch(() => undefined);
		if (!result?.data) {
			error = problemMessage(result?.error, m.error_generic());
			return;
		}
		lists = result.data.items;
		loaded = true;
	}

	$effect(() => {
		void load();
	});

	function countText(list: Summary): string {
		if (list.itemCount === 0) return m.shopping_count_none();
		if (list.openCount === 0) return m.shopping_count_done({ total: list.itemCount });
		return m.shopping_count({ open: list.openCount, total: list.itemCount });
	}

	async function create(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (name.trim() === '') {
			formError = m.shopping_error_name();
			return;
		}
		busy = true;
		formError = '';
		const result = await api
			.POST('/api/v1/shopping-lists', { body: { name: name.trim() } })
			.catch(() => undefined);
		busy = false;
		if (!result?.data) {
			formError = problemMessage(result?.error, m.error_generic());
			return;
		}
		name = '';
		await load();
	}

	async function rename(e: SubmitEvent, list: Summary) {
		e.preventDefault();
		if (newName.trim() === '') {
			renameError = m.shopping_error_name();
			return;
		}
		const result = await api
			.PUT('/api/v1/shopping-lists/{id}', {
				params: { path: { id: list.id } },
				body: { name: newName.trim() }
			})
			.catch(() => undefined);
		if (!result?.data) {
			renameError = problemMessage(result?.error, m.error_generic());
			return;
		}
		renaming = '';
		await load();
	}

	async function remove(list: Summary) {
		error = '';
		const result = await api
			.DELETE('/api/v1/shopping-lists/{id}', { params: { path: { id: list.id } } })
			.catch(() => undefined);
		// 404: another person removed it.
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
		}
		await load();
	}
</script>

<svelte:head><title>{m.shopping_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.shopping_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.shopping_intro()}</p>
</div>

<form class="flex flex-wrap items-end gap-2" onsubmit={create} novalidate>
	<Field label={m.shopping_new_name()} bind:value={name} maxlength={256} class="min-w-48 flex-1" />
	<Button type="submit" disabled={busy}>{m.shopping_create()}</Button>
</form>
{#if formError}<Alert tone="error">{formError}</Alert>{/if}

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if loaded}
	<Card>
		{#if lists.length === 0}
			<p class="text-sm text-muted-foreground">{m.shopping_empty()}</p>
		{:else}
			<ul class="grid gap-3">
				{#each lists as list (list.id)}
					<li class="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0">
						<div class="flex flex-wrap items-center gap-x-3 gap-y-2">
							<div class="min-w-0 flex-1 basis-56">
								<a
									href={resolve('/(app)/shopping/[id]', { id: list.id })}
									class="font-medium break-words text-primary underline-offset-4 hover:underline"
								>
									{list.name}
								</a>
								<p class="text-sm text-muted-foreground">{countText(list)}</p>
							</div>
							<div class="flex flex-wrap items-center gap-2">
								<RowActions
									name={list.name}
									onedit={() => {
										renaming = renaming === list.id ? '' : list.id;
										newName = list.name;
										renameError = '';
									}}
									ondelete={() => remove(list)}
								/>
							</div>
						</div>
						{#if renaming === list.id}
							<form
								class="grid gap-3 rounded-lg border bg-muted/30 p-3"
								onsubmit={(e) => rename(e, list)}
								novalidate
							>
								<Field label={m.shopping_rename()} bind:value={newName} maxlength={256} />
								{#if renameError}<Alert tone="error">{renameError}</Alert>{/if}
								<div class="flex flex-wrap gap-2">
									<Button type="submit">{m.data_save()}</Button>
									<Button variant="outline" onclick={() => (renaming = '')}>{m.cancel()}</Button>
								</div>
							</form>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</Card>
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.shopping_loading()}</p>
{/if}
