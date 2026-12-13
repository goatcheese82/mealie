<script lang="ts">
	import { resolve } from '$app/paths';
	import { problemMessage } from '#lib/api/problem.js';
	import type { User } from '#lib/auth/session.svelte.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { ORGANIZER_PARAMS } from '#lib/recipes/list-filter.js';
	import DataList from './DataList.svelte';
	import { organizerOps, setToolOnHand, type Organizer, type OrganizerKind } from './organizers.js';
	import { PagedList } from './paged-list.svelte.js';
	import { canOrganize } from './permissions.js';
	import RowActions from './RowActions.svelte';

	type Props = { kind: OrganizerKind; title: string; addLabel: string; user: User };
	let { kind, title, addLabel, user }: Props = $props();

	const ops = $derived(organizerOps[kind]);
	const editable = $derived(canOrganize(user));
	// The recipe list with this one picked.
	const recipesWith = (id: string) =>
		`${resolve('/(app)/recipes')}?${new URLSearchParams({ [ORGANIZER_PARAMS[kind]]: id })}`;
	const list = new PagedList<Organizer>((q, cursor) => organizerOps[kind].list(q, cursor));

	let newName = $state('');
	let error = $state('');
	let editing = $state<{ id: string; name: string } | null>(null);

	$effect(() => {
		void list.reload();
	});

	async function create(e: SubmitEvent) {
		e.preventDefault();
		const r = await ops.create(newName);
		error = r.ok ? '' : problemMessage(r.error, m.error_generic());
		if (!r.ok) return;
		newName = '';
		await list.reload();
	}

	async function rename(e: SubmitEvent) {
		e.preventDefault();
		if (!editing) return;
		const r = await ops.rename(editing.id, editing.name);
		error = r.ok ? '' : problemMessage(r.error, m.error_generic());
		if (!r.ok) return;
		editing = null;
		await list.reload();
	}

	async function remove(id: string) {
		const r = await ops.remove(id);
		error = r.ok ? '' : problemMessage(r.error, m.error_generic());
		await list.reload();
	}

	async function toggleOnHand(item: Organizer, onHand: boolean) {
		if (await setToolOnHand(item.id, onHand)) item.onHand = onHand;
		else error = m.error_generic();
	}
</script>

<svelte:head><title>{title} · {m.app_name()}</title></svelte:head>

{#if editable}
	<Card title={addLabel}>
		<form class="flex max-w-md items-end gap-2" onsubmit={create}>
			<Field class="flex-1" label={m.data_name()} bind:value={newName} maxlength={128} required />
			<Button type="submit">{m.data_add()}</Button>
		</form>
	</Card>
{/if}

<Card {title}>
	{#if error}<div class="mb-3"><Alert tone="error">{error}</Alert></div>{/if}
	<DataList {list}>
		{#snippet row(item: Organizer)}
			{#if editing?.id === item.id}
				<form class="flex flex-wrap items-end gap-2" onsubmit={rename}>
					<Field
						class="min-w-48 flex-1"
						label={m.data_name()}
						bind:value={editing.name}
						maxlength={128}
						required
					/>
					<Button type="submit" size="sm">{m.data_save()}</Button>
					<Button variant="outline" size="sm" onclick={() => (editing = null)}>{m.cancel()}</Button>
				</form>
			{:else}
				<div class="flex flex-wrap items-center gap-3">
					<div class="min-w-0 flex-1 basis-full sm:basis-0">
						<span class="font-medium">{item.name}</span>
						<span class="text-sm text-muted-foreground">
							·
							{#if item.recipeCount > 0}
								<!-- The address has a query, so there is no route to resolve. -->
								<!-- eslint-disable svelte/no-navigation-without-resolve -->
								<a
									href={recipesWith(item.id)}
									class="underline underline-offset-2 hover:text-foreground"
									aria-label={m.data_recipe_count_link({ name: item.name })}
								>
									{m.data_recipe_count({ count: item.recipeCount })}
								</a>
								<!-- eslint-enable svelte/no-navigation-without-resolve -->
							{:else}
								{m.data_recipe_count({ count: item.recipeCount })}
							{/if}
						</span>
					</div>
					{#if kind === 'tools'}
						<label class="flex items-center gap-2 text-sm">
							<input
								type="checkbox"
								class="size-4 accent-primary"
								checked={item.onHand}
								onchange={(e) => toggleOnHand(item, e.currentTarget.checked)}
							/>
							{m.data_on_hand()}
						</label>
					{/if}
					{#if editable}
						<RowActions
							name={item.name}
							onedit={() => (editing = { id: item.id, name: item.name })}
							ondelete={() => remove(item.id)}
						/>
					{/if}
				</div>
			{/if}
		{/snippet}
	</DataList>
</Card>
