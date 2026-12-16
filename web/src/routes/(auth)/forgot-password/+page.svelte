<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { m } from '#lib/paraglide/messages.js';

	let emailEnabled = $state<boolean | null>(null);
	let email = $state('');
	let sent = $state(false);
	let busy = $state(false);

	$effect(() => {
		void api
			.GET('/api/v1/auth/status')
			.then(({ data }) => (emailEnabled = data?.emailEnabled ?? false));
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		await api.POST('/api/v1/auth/forgot-password', { body: { email } });
		busy = false;
		sent = true;
	}
</script>

<svelte:head><title>{m.forgot_title()} · {m.app_name()}</title></svelte:head>

<Card title={m.forgot_title()} description={m.forgot_description()}>
	<div class="grid gap-4">
		{#if emailEnabled === false}
			<Alert>{m.forgot_no_email()}</Alert>
		{:else if sent}
			<Alert tone="success">{m.forgot_sent()}</Alert>
		{:else}
			<form class="grid gap-4" onsubmit={submit}>
				<Field
					label={m.field_email()}
					type="email"
					bind:value={email}
					autocomplete="email"
					required
				/>
				<Button type="submit" disabled={busy}>{m.forgot_submit()}</Button>
			</form>
		{/if}
		<a class="text-sm text-link underline-offset-4 hover:underline" href={resolve('/(auth)/login')}>
			{m.back_to_login()}
		</a>
	</div>
</Card>
