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
	import type { PageProps } from './$types';

	type Group = components['schemas']['AdminGroupOut'];

	let { data }: PageProps = $props();

	let groups = $state<Group[]>([]);
	let loaded = $state(false);
	let error = $state('');
	// The form. `editing` is the id of the group that it renames, or "new".
	let editing = $state('');
	let name = $state('');
	let householdName = $state('');
	let busy = $state(false);
	let formError = $state('');

	async function load() {
		const r = await api.GET('/api/v1/admin/groups').catch(() => undefined);
		if (r?.data) {
			groups = r.data;
			loaded = true;
		} else error = problemMessage(r?.error, m.admin_load_failed());
	}
	$effect(() => {
		if (data.user.permissions.admin) void load();
	});

	function open(group?: Group) {
		editing = group?.id ?? 'new';
		name = group?.name ?? '';
		householdName = m.admin_groups_first_household_default();
		formError = '';
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (!name.trim() || (editing === 'new' && !householdName.trim())) {
			formError = m.admin_error_name();
			return;
		}
		busy = true;
		formError = '';
		const r = await (
			editing === 'new'
				? api.POST('/api/v1/admin/groups', {
						body: { name: name.trim(), householdName: householdName.trim() }
					})
				: api.PUT('/api/v1/admin/groups/{id}', {
						params: { path: { id: editing } },
						body: { name: name.trim() }
					})
		).catch(() => undefined);
		busy = false;
		if (!r?.data) {
			formError = problemMessage(r?.error, m.error_generic());
			return;
		}
		editing = '';
		await load();
	}

	async function remove(group: Group) {
		error = '';
		const r = await api
			.DELETE('/api/v1/admin/groups/{id}', { params: { path: { id: group.id } } })
			.catch(() => undefined);
		if (!r?.response.ok && r?.response.status !== 404) {
			error = problemMessage(r?.error, m.error_generic());
		}
		if (editing === group.id) editing = '';
		await load();
	}
</script>

<svelte:head><title>{m.admin_groups_title()} · {m.app_name()}</title></svelte:head>

{#snippet form()}
	<form
		class="grid gap-4 rounded-lg border bg-muted/30 p-4"
		onsubmit={save}
		oninput={() => (formError = '')}
		novalidate
	>
		<Field label={m.data_name()} bind:value={name} maxlength={64} />
		{#if editing === 'new'}
			<Field
				label={m.admin_groups_first_household()}
				bind:value={householdName}
				maxlength={64}
				hint={m.admin_groups_first_household_hint()}
			/>
		{:else}
			<p class="text-xs text-muted-foreground">{m.admin_groups_slug_hint()}</p>
		{/if}
		{#if formError}<Alert tone="error">{formError}</Alert>{/if}
		<div class="flex flex-wrap gap-2">
			<Button type="submit" disabled={busy}>{m.data_save()}</Button>
			<Button variant="outline" onclick={() => (editing = '')}>{m.cancel()}</Button>
		</div>
	</form>
{/snippet}

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.admin_groups_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.admin_groups_intro()}</p>
</div>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if loaded}
	<div>
		<Button onclick={() => open()} aria-expanded={editing === 'new'}>{m.admin_groups_add()}</Button>
	</div>
	{#if editing === 'new'}{@render form()}{/if}

	<Card>
		<ul class="grid gap-3">
			{#each groups as group (group.id)}
				<li class="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0">
					<div class="flex flex-wrap items-start gap-x-3 gap-y-2">
						<div class="grid min-w-0 flex-1 basis-56 gap-0.5 text-sm">
							<p class="font-medium break-words">{group.name}</p>
							<p class="text-muted-foreground">
								{m.admin_groups_counts({
									households: group.households,
									users: group.users,
									recipes: group.recipes
								})}
							</p>
							<p class="text-muted-foreground">{m.admin_groups_slug({ slug: group.slug })}</p>
							<p>
								<a
									href="{resolve('/(app)/admin/households')}?group={group.id}"
									class="text-primary underline-offset-4 hover:underline"
								>
									{m.admin_groups_households_link({ name: group.name })}
								</a>
							</p>
						</div>
						<div class="flex flex-wrap items-center gap-2">
							<RowActions
								name={group.name}
								onedit={() => open(group)}
								ondelete={() => remove(group)}
							/>
						</div>
					</div>
					{#if editing === group.id}{@render form()}{/if}
				</li>
			{/each}
		</ul>
	</Card>
	<p class="text-sm text-muted-foreground">{m.admin_groups_delete_hint()}</p>
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.admin_loading()}</p>
{/if}
