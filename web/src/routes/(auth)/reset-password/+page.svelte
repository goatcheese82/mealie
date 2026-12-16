<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { m } from '#lib/paraglide/messages.js';

	const token = $derived(page.url.searchParams.get('token') ?? '');
	let password = $state('');
	let error = $state('');
	let done = $state(false);
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		const { response, error: err } = await api.POST('/api/v1/auth/reset-password', {
			body: { token, password }
		});
		busy = false;
		if (!response.ok) {
			error = problemMessage(err, m.error_generic());
			return;
		}
		done = true;
	}
</script>

<svelte:head><title>{m.reset_title()} · {m.app_name()}</title></svelte:head>

<Card title={m.reset_title()}>
	<div class="grid gap-4">
		{#if !token}
			<Alert tone="error">{m.reset_missing()}</Alert>
		{:else if done}
			<Alert tone="success">{m.reset_done()}</Alert>
		{:else}
			<form class="grid gap-4" onsubmit={submit}>
				{#if error}<Alert tone="error">{error}</Alert>{/if}
				<Field
					label={m.field_new_password()}
					hint={m.field_password_hint()}
					type="password"
					bind:value={password}
					autocomplete="new-password"
					minlength={8}
					maxlength={72}
					required
				/>
				<Button type="submit" disabled={busy}>{m.reset_submit()}</Button>
			</form>
		{/if}
		<a class="text-sm text-link underline-offset-4 hover:underline" href={resolve('/(auth)/login')}>
			{m.back_to_login()}
		</a>
	</div>
</Card>
