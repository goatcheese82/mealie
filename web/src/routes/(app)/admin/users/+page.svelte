<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import type { UserBody } from '#lib/admin/format.js';
	import UserForm from '#lib/admin/UserForm.svelte';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	type User = components['schemas']['AdminUserOut'];
	type Group = components['schemas']['AdminGroupOut'];
	type Household = components['schemas']['AdminHouseholdOut'];

	let { data }: PageProps = $props();

	let users = $state<User[]>([]);
	let groups = $state<Group[]>([]);
	let households = $state<Household[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let adding = $state(false);
	let query = $state('');

	const shown = $derived.by(() => {
		const q = query.trim().toLowerCase();
		if (!q) return users;
		return users.filter((u) =>
			[u.fullName, u.username, u.email, u.group.name, u.household.name].some((t) =>
				t.toLowerCase().includes(q)
			)
		);
	});

	async function load() {
		const [u, g, h] = await Promise.all([
			api.GET('/api/v1/admin/users').catch(() => undefined),
			api.GET('/api/v1/admin/groups').catch(() => undefined),
			api.GET('/api/v1/admin/households').catch(() => undefined)
		]);
		if (u?.data && g?.data && h?.data) {
			users = u.data;
			groups = g.data;
			households = h.data;
			loaded = true;
		} else error = problemMessage(u?.error ?? g?.error ?? h?.error, m.admin_load_failed());
	}
	$effect(() => {
		if (data.user.permissions.admin) void load();
	});

	async function create(body: UserBody): Promise<string | undefined> {
		const r = await api
			.POST('/api/v1/admin/users', { body: { ...body, password: body.password ?? '' } })
			.catch(() => undefined);
		if (!r?.data) return problemMessage(r?.error, m.error_generic());
		await goto(resolve('/(app)/admin/users/[id]', { id: r.data.id }));
	}
</script>

<svelte:head><title>{m.admin_users_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.admin_users_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.admin_users_intro()}</p>
</div>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if loaded}
	<div>
		<Button onclick={() => (adding = !adding)} aria-expanded={adding}>{m.admin_users_add()}</Button>
	</div>
	{#if adding}
		<UserForm {groups} {households} onsubmit={create} oncancel={() => (adding = false)} />
	{/if}

	<Card title={m.admin_users_list({ count: users.length })}>
		<label class="mb-4 grid max-w-sm gap-1.5 text-sm">
			<span class="font-medium">{m.admin_users_search()}</span>
			<input
				type="search"
				bind:value={query}
				class="h-9 rounded-md border border-input bg-transparent px-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
			/>
		</label>
		{#if shown.length === 0}
			<p class="text-sm text-muted-foreground">{m.admin_users_none()}</p>
		{:else}
			<ul class="grid gap-3">
				{#each shown as u (u.id)}
					<li
						class="flex flex-wrap items-start gap-x-3 gap-y-2 border-b pb-3 last:border-b-0 last:pb-0"
					>
						<div class="grid min-w-0 flex-1 basis-56 gap-0.5 text-sm">
							<p class="font-medium break-words">
								{u.fullName || u.username}
								{#if u.permissions.admin}
									<span class="ml-1 rounded-full bg-secondary px-2 py-0.5 text-xs font-normal">
										{m.admin_badge_admin()}
									</span>
								{/if}
								{#if u.locked}
									<span
										class="ml-1 rounded-full bg-destructive/10 px-2 py-0.5 text-xs font-normal text-destructive"
									>
										{m.admin_badge_locked()}
									</span>
								{/if}
							</p>
							<p class="break-all text-muted-foreground">{u.username} · {u.email}</p>
							<p>{u.group.name} · {u.household.name}</p>
						</div>
						<a
							href={resolve('/(app)/admin/users/[id]', { id: u.id })}
							class="rounded-md border px-3 py-1.5 text-sm hover:bg-accent"
							aria-label={m.data_edit_named({ name: u.fullName || u.username })}
						>
							{m.data_edit()}
						</a>
					</li>
				{/each}
			</ul>
		{/if}
	</Card>
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.admin_loading()}</p>
{/if}
