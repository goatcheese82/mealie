<script lang="ts">
	import { resolve } from '$app/paths';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import { safeNext, session } from '#lib/auth/session.svelte.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { m } from '#lib/paraglide/messages.js';

	let login = $state('');
	let password = $state('');
	let error = $state('');
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		const { data, error: err } = await api.POST('/api/v1/auth/login', {
			body: { login, password }
		});
		busy = false;
		if (!data) {
			error = problemMessage(err, m.error_generic());
			return;
		}
		session.user = data;
		// safeNext only returns paths on this site.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		await goto(safeNext(page.url.searchParams.get('next')));
	}
</script>

<svelte:head><title>{m.login_title()} · {m.app_name()}</title></svelte:head>

<Card title={m.login_title()}>
	<form class="grid gap-4" onsubmit={submit}>
		{#if error}<Alert tone="error">{error}</Alert>{/if}
		<Field label={m.field_login()} bind:value={login} autocomplete="username" required />
		<Field
			label={m.field_password()}
			type="password"
			bind:value={password}
			autocomplete="current-password"
			required
		/>
		<Button type="submit" disabled={busy}>{m.login_submit()}</Button>
		<div class="flex justify-between text-sm">
			<a class="underline-offset-4 hover:underline" href={resolve('/(auth)/forgot-password')}>
				{m.login_forgot()}
			</a>
			<a class="underline-offset-4 hover:underline" href={resolve('/(auth)/register')}>
				{m.login_register()}
			</a>
		</div>
	</form>
</Card>
