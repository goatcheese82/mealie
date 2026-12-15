<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import type { UserBody } from '#lib/admin/format.js';
	import UserForm from '#lib/admin/UserForm.svelte';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import CopyField from '#lib/components/ui/copy-field.svelte';
	import RowActions from '#lib/data/RowActions.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { PageProps } from './$types';

	type User = components['schemas']['AdminUserOut'];
	type Group = components['schemas']['AdminGroupOut'];
	type Household = components['schemas']['AdminHouseholdOut'];

	let { data }: PageProps = $props();
	const id = $derived(page.params.id ?? '');
	const self = $derived(id === data.user.id);

	let user = $state<User | null>(null);
	let groups = $state<Group[]>([]);
	let households = $state<Household[]>([]);
	let missing = $state(false);
	let error = $state('');
	let saved = $state(false);
	let resetLink = $state('');
	let unlocked = $state(false);

	async function load() {
		const [u, g, h] = await Promise.all([
			api.GET('/api/v1/admin/users/{id}', { params: { path: { id } } }).catch(() => undefined),
			api.GET('/api/v1/admin/groups').catch(() => undefined),
			api.GET('/api/v1/admin/households').catch(() => undefined)
		]);
		if (u?.response.status === 404) {
			missing = true;
			return;
		}
		if (u?.data && g?.data && h?.data) {
			user = u.data;
			groups = g.data;
			households = h.data;
		} else error = problemMessage(u?.error ?? g?.error ?? h?.error, m.admin_load_failed());
	}
	$effect(() => {
		if (data.user.permissions.admin && id) void load();
	});

	async function save(body: UserBody): Promise<string | undefined> {
		saved = false;
		const r = await api
			.PUT('/api/v1/admin/users/{id}', { params: { path: { id } }, body })
			.catch(() => undefined);
		if (!r?.data) return problemMessage(r?.error, m.error_generic());
		user = r.data;
		saved = true;
	}

	async function unlock() {
		error = '';
		const r = await api
			.POST('/api/v1/admin/users/{id}/unlock', { params: { path: { id } } })
			.catch(() => undefined);
		if (!r?.response.ok) {
			error = problemMessage(r?.error, m.error_generic());
			return;
		}
		unlocked = true;
		if (user) user = { ...user, locked: false, failedLogins: 0 };
	}

	async function makeResetLink() {
		error = '';
		const r = await api
			.POST('/api/v1/admin/users/{id}/reset-link', { params: { path: { id } } })
			.catch(() => undefined);
		if (r?.data) resetLink = r.data.link;
		else error = problemMessage(r?.error, m.error_generic());
	}

	async function remove() {
		error = '';
		const r = await api
			.DELETE('/api/v1/admin/users/{id}', { params: { path: { id } } })
			.catch(() => undefined);
		if (!r?.response.ok && r?.response.status !== 404) {
			error = problemMessage(r?.error, m.error_generic());
			return;
		}
		await goto(resolve('/(app)/admin/users'));
	}
</script>

<svelte:head>
	<title>{user?.fullName || user?.username || m.admin_users_title()} · {m.app_name()}</title>
</svelte:head>

<p class="text-sm">
	<a href={resolve('/(app)/admin/users')} class="text-primary underline-offset-4 hover:underline">
		{m.admin_users_back()}
	</a>
</p>

{#if missing}
	<Alert>{m.admin_user_missing()}</Alert>
{:else if user}
	<div>
		<h1 class="text-3xl font-semibold tracking-tight break-words">
			{user.fullName || user.username}
		</h1>
		<p class="mt-1 text-sm text-muted-foreground">
			{m.admin_user_since({
				date: new Date(user.createdAt).toLocaleDateString(getLocale(), { dateStyle: 'medium' })
			})}
			{#if user.authMethod !== 'password'}· {m.admin_user_auth({ method: user.authMethod })}{/if}
		</p>
	</div>
	{#if error}<Alert tone="error">{error}</Alert>{/if}

	<Card title={m.admin_user_account()}>
		<UserForm {user} {groups} {households} onsubmit={save} />
		{#if saved}<div class="mt-3"><Alert tone="success">{m.admin_saved()}</Alert></div>{/if}
		{#if self}<p class="mt-3 text-sm text-muted-foreground">{m.admin_user_self_hint()}</p>{/if}
	</Card>

	<Card title={m.admin_user_sign_in()}>
		<div class="grid gap-4 text-sm">
			{#if user.locked}
				<div class="grid gap-2">
					<p>{m.admin_user_locked({ count: user.failedLogins })}</p>
					<div><Button variant="outline" onclick={unlock}>{m.admin_user_unlock()}</Button></div>
				</div>
			{:else if unlocked}
				<Alert tone="success">{m.admin_user_unlocked()}</Alert>
			{:else}
				<p class="text-muted-foreground">{m.admin_user_not_locked()}</p>
			{/if}
			<div class="grid gap-2">
				<p class="text-muted-foreground">{m.admin_user_reset_hint()}</p>
				<div><Button variant="outline" onclick={makeResetLink}>{m.admin_user_reset()}</Button></div>
				{#if resetLink}<CopyField label={m.admin_user_reset_link()} value={resetLink} />{/if}
			</div>
		</div>
	</Card>

	{#if !self}
		<Card title={m.admin_user_delete_title()} description={m.admin_user_delete_hint()}>
			<div class="flex flex-wrap items-center gap-2">
				<RowActions name={user.fullName || user.username} ondelete={remove} />
			</div>
		</Card>
	{/if}
{:else if error}
	<Alert tone="error">{error}</Alert>
{:else}
	<p class="text-sm text-muted-foreground" role="status">{m.admin_loading()}</p>
{/if}
