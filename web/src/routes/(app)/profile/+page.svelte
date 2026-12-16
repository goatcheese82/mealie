<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import { session } from '#lib/auth/session.svelte.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import ThemeSwitch from '#lib/theme/ThemeSwitch.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	// The form starts from the loaded user and then belongs to the person editing it.
	// svelte-ignore state_referenced_locally
	const start = data.user;
	let email = $state(start.email);
	let username = $state(start.username);
	let fullName = $state(start.fullName);
	let profileMsg = $state<{ tone: 'error' | 'success'; text: string } | null>(null);

	let current = $state('');
	let next = $state('');
	let passwordMsg = $state<{ tone: 'error' | 'success'; text: string } | null>(null);

	async function saveProfile(e: SubmitEvent) {
		e.preventDefault();
		const { data: u, error } = await api.PUT('/api/v1/me', { body: { email, username, fullName } });
		if (!u) {
			profileMsg = { tone: 'error', text: problemMessage(error, m.error_generic()) };
			return;
		}
		session.user = u;
		profileMsg = { tone: 'success', text: m.saved() };
	}

	async function changePassword(e: SubmitEvent) {
		e.preventDefault();
		const { response, error } = await api.POST('/api/v1/me/password', {
			body: { current, new: next }
		});
		if (!response.ok) {
			passwordMsg = { tone: 'error', text: problemMessage(error, m.error_generic()) };
			return;
		}
		current = '';
		next = '';
		passwordMsg = { tone: 'success', text: m.password_changed() };
	}
</script>

<svelte:head><title>{m.profile_title()} · {m.app_name()}</title></svelte:head>

<h1 class="text-3xl font-semibold tracking-tight">{m.profile_title()}</h1>

<Card title={m.profile_title()}>
	<form class="grid max-w-md gap-4" onsubmit={saveProfile}>
		{#if profileMsg}<Alert tone={profileMsg.tone}>{profileMsg.text}</Alert>{/if}
		<Field label={m.field_full_name()} bind:value={fullName} autocomplete="name" />
		<Field label={m.field_email()} type="email" bind:value={email} autocomplete="email" required />
		<Field
			label={m.field_username()}
			hint={m.field_username_hint()}
			bind:value={username}
			autocomplete="username"
			pattern={'[A-Za-z0-9._\\-]{2,64}'}
			required
		/>
		<Button type="submit" class="justify-self-start">{m.profile_submit()}</Button>
	</form>
</Card>

{#if data.user.authMethod === 'password'}
	<Card title={m.password_title()} description={m.password_description()}>
		<form class="grid max-w-md gap-4" onsubmit={changePassword}>
			{#if passwordMsg}<Alert tone={passwordMsg.tone}>{passwordMsg.text}</Alert>{/if}
			<Field
				label={m.field_current_password()}
				type="password"
				bind:value={current}
				autocomplete="current-password"
				required
			/>
			<Field
				label={m.field_new_password()}
				hint={m.field_password_hint()}
				type="password"
				bind:value={next}
				autocomplete="new-password"
				minlength={8}
				maxlength={72}
				required
			/>
			<Button type="submit" class="justify-self-start">{m.password_submit()}</Button>
		</form>
	</Card>
{/if}

<Card title={m.theme_label()} description={m.theme_hint()}>
	<ThemeSwitch />
</Card>
