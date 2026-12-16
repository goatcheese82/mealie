<script lang="ts">
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import RowActions from '#lib/data/RowActions.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	type Group = components['schemas']['AdminGroupOut'];
	type Household = components['schemas']['AdminHouseholdOut'];

	const days = [m.day_0, m.day_1, m.day_2, m.day_3, m.day_4, m.day_5, m.day_6];

	let { data }: PageProps = $props();

	let groups = $state<Group[]>([]);
	let households = $state<Household[]>([]);
	let loaded = $state(false);
	let error = $state('');
	// Only the households of this group, or of every group when empty.
	let filter = $derived(page.url.searchParams.get('group') ?? '');

	// The form. `editing` is the id of the household that it changes, or "new".
	let editing = $state('');
	let groupId = $state('');
	let name = $state('');
	let isPrivate = $state(true);
	let lockRecipeEdits = $state(true);
	let firstDay = $state('0');
	let busy = $state(false);
	let formError = $state('');

	const shown = $derived(filter ? households.filter((h) => h.group.id === filter) : households);

	async function load() {
		const [g, h] = await Promise.all([
			api.GET('/api/v1/admin/groups').catch(() => undefined),
			api.GET('/api/v1/admin/households').catch(() => undefined)
		]);
		if (g?.data && h?.data) {
			groups = g.data;
			households = h.data;
			loaded = true;
		} else error = problemMessage(g?.error ?? h?.error, m.admin_load_failed());
	}
	$effect(() => {
		if (data.user.permissions.admin) void load();
	});

	function open(h?: Household) {
		editing = h?.id ?? 'new';
		groupId = h?.group.id ?? (filter || groups[0]?.id) ?? '';
		name = h?.name ?? '';
		isPrivate = h?.private ?? true;
		lockRecipeEdits = h?.lockRecipeEdits ?? true;
		firstDay = String(h?.firstDayOfWeek ?? 0);
		formError = '';
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (!name.trim()) {
			formError = m.admin_error_name();
			return;
		}
		busy = true;
		formError = '';
		const r = await (
			editing === 'new'
				? api.POST('/api/v1/admin/households', { body: { groupId, name: name.trim() } })
				: api.PUT('/api/v1/admin/households/{id}', {
						params: { path: { id: editing } },
						body: {
							name: name.trim(),
							private: isPrivate,
							lockRecipeEdits,
							firstDayOfWeek: Number(firstDay)
						}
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

	async function remove(h: Household) {
		error = '';
		const r = await api
			.DELETE('/api/v1/admin/households/{id}', { params: { path: { id: h.id } } })
			.catch(() => undefined);
		if (!r?.response.ok && r?.response.status !== 404) {
			error = problemMessage(r?.error, m.error_generic());
		}
		if (editing === h.id) editing = '';
		await load();
	}
</script>

<svelte:head><title>{m.admin_households_title()} · {m.app_name()}</title></svelte:head>

{#snippet form()}
	<form
		class="grid gap-4 rounded-lg border bg-muted/30 p-4"
		onsubmit={save}
		oninput={() => (formError = '')}
		novalidate
	>
		{#if editing === 'new'}
			<Select label={m.admin_group()} bind:value={groupId}>
				{#each groups as g (g.id)}
					<option value={g.id}>{g.name}</option>
				{/each}
			</Select>
		{/if}
		<Field label={m.data_name()} bind:value={name} maxlength={64} />
		{#if editing !== 'new'}
			<Checkbox label={m.household_private()} bind:checked={isPrivate} />
			<Checkbox label={m.household_lock_recipe_edits()} bind:checked={lockRecipeEdits} />
			<Select label={m.household_first_day()} bind:value={firstDay} class="max-w-60">
				{#each days as day, i (i)}
					<option value={String(i)}>{day()}</option>
				{/each}
			</Select>
		{/if}
		{#if formError}<Alert tone="error">{formError}</Alert>{/if}
		<div class="flex flex-wrap gap-2">
			<Button type="submit" disabled={busy}>{m.data_save()}</Button>
			<Button variant="outline" onclick={() => (editing = '')}>{m.cancel()}</Button>
		</div>
	</form>
{/snippet}

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.admin_households_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.admin_households_intro()}</p>
</div>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if loaded}
	<div class="flex flex-wrap items-end gap-3">
		<Button onclick={() => open()} aria-expanded={editing === 'new'}>
			{m.admin_households_add()}
		</Button>
		<Select label={m.admin_households_filter()} bind:value={filter} class="max-w-60">
			<option value="">{m.admin_households_all_groups()}</option>
			{#each groups as g (g.id)}
				<option value={g.id}>{g.name}</option>
			{/each}
		</Select>
	</div>
	{#if editing === 'new'}{@render form()}{/if}

	<Card>
		{#if shown.length === 0}
			<p class="text-sm text-muted-foreground">{m.admin_households_none()}</p>
		{:else}
			<ul class="grid gap-3">
				{#each shown as h (h.id)}
					<li class="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0">
						<div class="flex flex-wrap items-start gap-x-3 gap-y-2">
							<div class="grid min-w-0 flex-1 basis-56 gap-0.5 text-sm">
								<p class="font-medium break-words">
									{h.name}
									{#if !h.private}
										<span class="ml-1 rounded-full bg-secondary px-2 py-0.5 text-xs font-normal">
											{m.admin_badge_public()}
										</span>
									{/if}
								</p>
								<p>{h.group.name}</p>
								<p class="text-muted-foreground">
									{m.admin_households_counts({ users: h.users, recipes: h.recipes })}
								</p>
							</div>
							<div class="flex flex-wrap items-center gap-2">
								<RowActions name={h.name} onedit={() => open(h)} ondelete={() => remove(h)} />
							</div>
						</div>
						{#if editing === h.id}{@render form()}{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</Card>
	<p class="text-sm text-muted-foreground">{m.admin_households_delete_hint()}</p>
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.admin_loading()}</p>
{/if}
