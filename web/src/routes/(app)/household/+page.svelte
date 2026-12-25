<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import CopyField from '#lib/components/ui/copy-field.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	type Member = components['schemas']['MemberOut'];
	type Invite = components['schemas']['InviteOut'];
	type Household = components['schemas']['HouseholdOut'];

	let { data }: PageProps = $props();
	const perms = $derived(data.user.permissions);
	const canManage = $derived(perms.admin || perms.manageHousehold);
	const canInvite = $derived(canManage || perms.invite);
	const canManageGroup = $derived(perms.admin || perms.manageGroup);

	const days = [m.day_0, m.day_1, m.day_2, m.day_3, m.day_4, m.day_5, m.day_6];
	const fmt = (d: string) => new Date(d).toLocaleDateString(getLocale());

	let household = $state<Household | null>(null);
	// "Private" as the server has it. The checkbox can be another value before a save.
	let savedPrivate = $state(true);
	const publicUrl = $derived(
		location.origin + resolve('/(public)/g/[group]', { group: data.user.group.slug })
	);
	let settingsMsg = $state<{ tone: 'error' | 'success'; text: string } | null>(null);
	let members = $state<Member[]>([]);
	let memberMsg = $state('');
	let invites = $state<Invite[]>([]);
	let inviteEmail = $state('');
	let inviteUses = $state('1');
	let newInvite = $state<{ link: string; email?: string; emailed: boolean } | null>(null);
	let inviteError = $state('');
	let households = $state<Household[]>([]);
	let newHousehold = $state('');
	let householdError = $state('');

	async function loadAll() {
		const [h, mem, hs] = await Promise.all([
			api.GET('/api/v1/households/self'),
			api.GET('/api/v1/households/self/members'),
			api.GET('/api/v1/groups/self/households')
		]);
		household = h.data ?? null;
		savedPrivate = household?.private ?? true;
		members = mem.data ?? [];
		households = hs.data ?? [];
		if (canInvite) await loadInvites();
	}

	async function loadInvites() {
		const { data } = await api.GET('/api/v1/households/self/invites');
		invites = data ?? [];
	}

	$effect(() => {
		void loadAll();
	});

	async function saveSettings(e: SubmitEvent) {
		e.preventDefault();
		if (!household) return;
		const { data: h, error } = await api.PUT('/api/v1/households/self', {
			body: {
				name: household.name,
				private: household.private,
				lockRecipeEdits: household.lockRecipeEdits,
				firstDayOfWeek: household.firstDayOfWeek
			}
		});
		settingsMsg = h
			? { tone: 'success', text: m.saved() }
			: { tone: 'error', text: problemMessage(error, m.error_generic()) };
		if (h) {
			household = h;
			savedPrivate = h.private;
		}
	}

	async function savePermissions(member: Member) {
		memberMsg = '';
		const { error } = await api.PUT('/api/v1/households/self/members/{id}/permissions', {
			params: { path: { id: member.id } },
			body: {
				manageHousehold: member.permissions.manageHousehold,
				invite: member.permissions.invite,
				organize: member.permissions.organize
			}
		});
		memberMsg = error ? problemMessage(error, m.error_generic()) : m.saved();
	}

	async function createInvite(e: SubmitEvent) {
		e.preventDefault();
		inviteError = '';
		const email = inviteEmail.trim();
		const { data: inv, error } = await api.POST('/api/v1/households/self/invites', {
			body: { uses: Number(inviteUses) || 1, ...(email ? { email } : {}) }
		});
		if (!inv) {
			inviteError = problemMessage(error, m.error_generic());
			return;
		}
		newInvite = { link: inv.link, email: inv.email ?? undefined, emailed: inv.emailed };
		inviteEmail = '';
		await loadInvites();
	}

	async function revoke(id: string) {
		await api.DELETE('/api/v1/households/self/invites/{id}', { params: { path: { id } } });
		await loadInvites();
	}

	async function addHousehold(e: SubmitEvent) {
		e.preventDefault();
		householdError = '';
		const { data: h, error } = await api.POST('/api/v1/groups/self/households', {
			body: { name: newHousehold }
		});
		if (!h) {
			householdError = problemMessage(error, m.error_generic());
			return;
		}
		newHousehold = '';
		households = [...households, h];
	}
</script>

<svelte:head><title>{m.household_title()} · {m.app_name()}</title></svelte:head>

<h1 class="text-3xl font-semibold tracking-tight">{household?.name ?? m.household_title()}</h1>

{#if household && canManage}
	<Card title={m.household_settings()}>
		<form class="grid max-w-md gap-4" onsubmit={saveSettings}>
			{#if settingsMsg}<Alert tone={settingsMsg.tone}>{settingsMsg.text}</Alert>{/if}
			<Field label={m.household_name()} bind:value={household.name} maxlength={64} required />
			<Checkbox label={m.household_lock_recipe_edits()} bind:checked={household.lockRecipeEdits} />
			<Checkbox label={m.household_private()} bind:checked={household.private} />
			{#if !savedPrivate}
				<div class="grid gap-1.5">
					<CopyField label={m.household_public_page()} value={publicUrl} />
					<p class="text-xs font-normal text-muted-foreground">{m.household_public_page_hint()}</p>
				</div>
			{/if}
			<label class="grid gap-1.5 text-sm font-medium">
				{m.household_first_day()}
				<select
					class="h-9 rounded-md border border-input bg-card px-3 text-sm font-normal"
					bind:value={household.firstDayOfWeek}
				>
					{#each days as day, i (i)}
						<option value={i}>{day()}</option>
					{/each}
				</select>
			</label>
			<Button type="submit" class="justify-self-start">{m.household_submit()}</Button>
		</form>
	</Card>
{/if}

<Card title={m.household_integrations()}>
	<ul class="grid gap-3 text-sm">
		<li>
			<a
				href={resolve('/(app)/household/actions')}
				class="font-medium text-link underline-offset-4 hover:underline"
			>
				{m.household_actions_link()}
			</a>
			<p class="text-muted-foreground">{m.household_actions_hint()}</p>
		</li>
		{#if canManage}
			<li>
				<a
					href={resolve('/(app)/household/webhooks')}
					class="font-medium text-link underline-offset-4 hover:underline"
				>
					{m.household_webhooks_link()}
				</a>
				<p class="text-muted-foreground">{m.household_webhooks_hint()}</p>
			</li>
			<li>
				<a
					href={resolve('/(app)/household/notifiers')}
					class="font-medium text-link underline-offset-4 hover:underline"
				>
					{m.household_notifiers_link()}
				</a>
				<p class="text-muted-foreground">{m.household_notifiers_hint()}</p>
			</li>
			<li>
				<a
					href={resolve('/(app)/household/microsoft-todo')}
					class="font-medium text-link underline-offset-4 hover:underline"
				>
					{m.household_mstodo_link()}
				</a>
				<p class="text-muted-foreground">{m.household_mstodo_hint()}</p>
			</li>
		{/if}
	</ul>
</Card>

<Card title={m.members_title()}>
	{#if memberMsg}<div class="mb-3"><Alert>{memberMsg}</Alert></div>{/if}
	<ul class="divide-y">
		{#each members as member (member.id)}
			{@const self = member.id === data.user.id}
			<li class="grid gap-2 py-3">
				<div class="flex flex-wrap items-baseline gap-2">
					<span class="font-medium">{member.fullName || member.username}</span>
					<span class="text-sm text-muted-foreground">{member.email}</span>
					{#if self}<span class="text-xs text-muted-foreground">({m.members_you()})</span>{/if}
					{#if member.permissions.admin}
						<span class="rounded bg-muted px-1.5 text-xs">{m.perm_admin()}</span>
					{/if}
					{#if member.locked}
						<span class="rounded bg-destructive/10 px-1.5 text-xs text-destructive">
							{m.members_locked()}
						</span>
					{/if}
				</div>
				{#if canManage && !self}
					<div class="flex flex-wrap items-center gap-4">
						<Checkbox
							label={m.perm_manage_household()}
							bind:checked={member.permissions.manageHousehold}
						/>
						<Checkbox label={m.perm_invite()} bind:checked={member.permissions.invite} />
						<Checkbox label={m.perm_organize()} bind:checked={member.permissions.organize} />
						<Button variant="outline" size="sm" onclick={() => savePermissions(member)}>
							{m.members_save()}
						</Button>
					</div>
				{/if}
			</li>
		{/each}
	</ul>
</Card>

{#if canInvite}
	<Card title={m.invites_title()} description={m.invites_description()}>
		<div class="grid gap-6">
			<form class="grid max-w-md gap-4" onsubmit={createInvite}>
				{#if inviteError}<Alert tone="error">{inviteError}</Alert>{/if}
				<Field
					label={m.invites_email()}
					hint={m.invites_email_hint()}
					type="email"
					bind:value={inviteEmail}
				/>
				<Field label={m.invites_uses()} type="number" min={1} max={100} bind:value={inviteUses} />
				<Button type="submit" class="justify-self-start">{m.invites_create()}</Button>
			</form>
			{#if newInvite}
				<div class="grid gap-2">
					{#if newInvite.emailed && newInvite.email}
						<Alert tone="success">{m.invites_emailed({ email: newInvite.email })}</Alert>
					{/if}
					<CopyField label={m.invites_link()} value={newInvite.link} />
				</div>
			{/if}
			{#if invites.length === 0}
				<p class="text-sm text-muted-foreground">{m.invites_empty()}</p>
			{:else}
				<ul class="divide-y">
					{#each invites as inv (inv.id)}
						<li class="flex items-center gap-4 py-3 text-sm">
							<div class="min-w-0 flex-1">
								<p>{inv.email ?? m.invites_uses_left({ count: inv.usesLeft })}</p>
								<p class="text-xs text-muted-foreground">
									{m.invites_expires({ date: fmt(inv.expiresAt) })}
								</p>
							</div>
							<Button variant="outline" size="sm" onclick={() => revoke(inv.id)}>
								{m.invites_revoke()}
							</Button>
						</li>
					{/each}
				</ul>
			{/if}
		</div>
	</Card>
{/if}

<Card title={m.households_title()}>
	<ul class="grid gap-1 text-sm">
		{#each households as h (h.id)}
			<li>{h.name}</li>
		{/each}
	</ul>
	{#if canManageGroup}
		<form class="mt-4 flex max-w-md items-end gap-2" onsubmit={addHousehold}>
			<Field class="flex-1" label={m.households_name()} bind:value={newHousehold} required />
			<Button type="submit">{m.households_add()}</Button>
		</form>
		{#if householdError}<div class="mt-2"><Alert tone="error">{householdError}</Alert></div>{/if}
	{/if}
</Card>
