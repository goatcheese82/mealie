<script lang="ts">
	import { resolve } from '$app/paths';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import { session } from '#lib/auth/session.svelte.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { m } from '#lib/paraglide/messages.js';

	const invite = $derived(page.url.searchParams.get('invite') ?? '');
	let allowSignup = $state<boolean | null>(null);
	let email = $state('');
	let username = $state('');
	let fullName = $state('');
	let password = $state('');
	let error = $state('');
	let busy = $state(false);

	$effect(() => {
		void api
			.GET('/api/v1/auth/status')
			.then(({ data }) => (allowSignup = data?.allowSignup ?? false));
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		const { data, error: err } = await api.POST('/api/v1/auth/register', {
			body: { email, username, fullName, password, ...(invite ? { invite } : {}) }
		});
		busy = false;
		if (!data) {
			error = problemMessage(err, m.error_generic());
			return;
		}
		session.user = data;
		await goto(resolve('/(app)'));
	}
</script>

<svelte:head><title>{m.register_title()} · {m.app_name()}</title></svelte:head>

<Card title={m.register_title()} description={invite ? m.register_invited() : undefined}>
	{#if !invite && allowSignup === false}
		<div class="grid gap-4">
			<Alert>{m.register_closed()}</Alert>
			<a
				class="text-sm text-link underline-offset-4 hover:underline"
				href={resolve('/(auth)/login')}
			>
				{m.back_to_login()}
			</a>
		</div>
	{:else}
		<form class="grid gap-4" onsubmit={submit}>
			{#if error}<Alert tone="error">{error}</Alert>{/if}
			<Field label={m.field_full_name()} bind:value={fullName} autocomplete="name" />
			<Field
				label={m.field_email()}
				type="email"
				bind:value={email}
				autocomplete="email"
				required
			/>
			<Field
				label={m.field_username()}
				hint={m.field_username_hint()}
				bind:value={username}
				autocomplete="username"
				pattern={'[A-Za-z0-9._\\-]{2,64}'}
				required
			/>
			<Field
				label={m.field_password()}
				hint={m.field_password_hint()}
				type="password"
				bind:value={password}
				autocomplete="new-password"
				minlength={8}
				maxlength={72}
				required
			/>
			<Button type="submit" disabled={busy}>{m.register_submit()}</Button>
			<a
				class="text-sm text-link underline-offset-4 hover:underline"
				href={resolve('/(auth)/login')}
			>
				{m.register_have_account()}
			</a>
		</form>
	{/if}
</Card>
