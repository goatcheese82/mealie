<script lang="ts">
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { householdsOf, type UserBody } from './format.js';

	type User = components['schemas']['AdminUserOut'];
	type Group = components['schemas']['AdminGroupOut'];
	type Household = components['schemas']['AdminHouseholdOut'];

	type Props = {
		/** The person to change. Leave it out for a new person, who needs a password. */
		user?: User;
		groups: Group[];
		households: Household[];
		/** Saves the body. It returns an error to show, or nothing when it saved. */
		onsubmit: (body: UserBody) => Promise<string | undefined>;
		oncancel?: () => void;
	};
	let { user, groups, households, onsubmit, oncancel }: Props = $props();

	// The form starts from the person; a new person starts in the first group.
	let fullName = $state('');
	let username = $state('');
	let email = $state('');
	let password = $state('');
	let groupId = $state('');
	let householdId = $state('');
	let admin = $state(false);
	let manageGroup = $state(false);
	let manageHousehold = $state(false);
	let invite = $state(false);
	let organize = $state(false);
	let busy = $state(false);
	let error = $state('');

	$effect.pre(() => {
		fullName = user?.fullName ?? '';
		username = user?.username ?? '';
		email = user?.email ?? '';
		groupId = user?.group.id ?? groups[0]?.id ?? '';
		householdId = user?.household.id ?? '';
		admin = user?.permissions.admin ?? false;
		manageGroup = user?.permissions.manageGroup ?? false;
		manageHousehold = user?.permissions.manageHousehold ?? false;
		invite = user?.permissions.invite ?? false;
		organize = user?.permissions.organize ?? false;
	});

	const choices = $derived(householdsOf(households, groupId));
	// A household of another group cannot stay chosen.
	$effect(() => {
		if (!choices.some((h) => h.id === householdId)) householdId = choices[0]?.id ?? '';
	});

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (!/^[A-Za-z0-9._-]{2,64}$/.test(username.trim())) {
			error = m.admin_user_error_username();
			return;
		}
		if (!/^\S+@\S+\.\S+$/.test(email.trim())) {
			error = m.admin_user_error_email();
			return;
		}
		if (!user && (password.length < 8 || password.length > 72)) {
			error = m.admin_user_error_password();
			return;
		}
		if (!householdId) {
			error = m.admin_user_error_household();
			return;
		}
		busy = true;
		error = '';
		const body: UserBody = {
			groupId,
			householdId,
			email: email.trim(),
			username: username.trim(),
			fullName: fullName.trim(),
			permissions: { admin, manageGroup, manageHousehold, invite, organize }
		};
		if (!user) body.password = password;
		error = (await onsubmit(body)) ?? '';
		busy = false;
	}
</script>

<!-- A change in the form takes an old error away. -->
<form
	class="grid gap-4 rounded-lg border bg-muted/30 p-4"
	onsubmit={save}
	oninput={() => (error = '')}
	novalidate
>
	<div class="grid gap-4 sm:grid-cols-2">
		<Field label={m.admin_user_full_name()} bind:value={fullName} maxlength={128} />
		<Field
			label={m.admin_user_username()}
			bind:value={username}
			maxlength={64}
			autocomplete="off"
			spellcheck={false}
		/>
		<Field label={m.admin_user_email()} bind:value={email} type="email" maxlength={254} />
		{#if !user}
			<Field
				label={m.admin_user_password()}
				bind:value={password}
				type="password"
				autocomplete="new-password"
				maxlength={72}
				hint={m.admin_user_password_hint()}
			/>
		{/if}
		<Select label={m.admin_group()} bind:value={groupId}>
			{#each groups as g (g.id)}
				<option value={g.id}>{g.name}</option>
			{/each}
		</Select>
		<Select label={m.admin_household()} bind:value={householdId}>
			{#each choices as h (h.id)}
				<option value={h.id}>{h.name}</option>
			{/each}
		</Select>
	</div>
	<fieldset class="grid gap-2">
		<legend class="mb-1 text-sm font-medium">{m.admin_user_permissions()}</legend>
		<Checkbox label={m.admin_permission_admin()} bind:checked={admin} />
		<Checkbox label={m.admin_permission_manage_group()} bind:checked={manageGroup} />
		<Checkbox label={m.admin_permission_manage_household()} bind:checked={manageHousehold} />
		<Checkbox label={m.admin_permission_invite()} bind:checked={invite} />
		<Checkbox label={m.admin_permission_organize()} bind:checked={organize} />
	</fieldset>
	{#if error}<Alert tone="error">{error}</Alert>{/if}
	<div class="flex flex-wrap gap-2">
		<Button type="submit" disabled={busy}>{m.data_save()}</Button>
		{#if oncancel}
			<Button variant="outline" onclick={oncancel}>{m.cancel()}</Button>
		{/if}
	</div>
</form>
