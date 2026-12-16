<script lang="ts">
	import { resolve } from '$app/paths';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import type { components } from '#lib/api/schema.js';
	import { problemMessage } from '#lib/api/problem.js';
	import { oidcErrorMessage, oidcStartUrl } from '#lib/auth/oidc.js';
	import { safeNext, session } from '#lib/auth/session.svelte.js';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { m } from '#lib/paraglide/messages.js';

	type Status = components['schemas']['SetupStatusOutputBody'];

	let login = $state('');
	let password = $state('');
	let error = $state('');
	let busy = $state(false);
	let status = $state<Status | null>(null);
	let leaving = $state(false);

	const next = $derived(page.url.searchParams.get('next'));
	const provider = $derived(status?.oidc.providerName ?? '');
	const oidcError = $derived(oidcErrorMessage(page.url.searchParams.get('error'), provider));

	$effect(() => {
		void api.GET('/api/v1/auth/status').then(({ data }) => {
			if (!data) return;
			status = data;
			// ?direct shows this page to sign in with a password.
			const direct = page.url.searchParams.has('direct') || page.url.searchParams.has('error');
			if (data.oidc.enabled && data.oidc.autoRedirect && !direct) {
				leaving = true;
				window.location.assign(oidcStartUrl(next));
			}
		});
	});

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
		await goto(safeNext(next));
	}
</script>

<svelte:head><title>{m.login_title()} · {m.app_name()}</title></svelte:head>

<Card title={m.login_title()}>
	{#if leaving}
		<p class="text-sm text-muted-foreground" role="status">
			{m.login_redirecting({ provider })}
		</p>
	{/if}
	{#if oidcError}<div class="mb-4"><Alert tone="error">{oidcError}</Alert></div>{/if}
	{#if status?.oidc.enabled}
		<div class="mb-4 grid gap-4">
			<!-- The server starts the sign-in. It is not a page of the app. -->
			<!-- eslint-disable svelte/no-navigation-without-resolve -->
			<a href={oidcStartUrl(next)} class={buttonVariants({ variant: 'outline' })}>
				<!-- eslint-enable svelte/no-navigation-without-resolve -->
				{m.login_oidc({ provider })}
			</a>
			<p class="text-center text-xs text-muted-foreground">{m.login_or()}</p>
		</div>
	{/if}
	<form class="grid gap-4" onsubmit={submit}>
		{#if error}<Alert tone="error">{error}</Alert>{/if}
		{#if status?.ldap}<p class="text-sm text-muted-foreground">{m.login_ldap_hint()}</p>{/if}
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
			<a
				class="text-link underline-offset-4 hover:underline"
				href={resolve('/(auth)/forgot-password')}
			>
				{m.login_forgot()}
			</a>
			<a class="text-link underline-offset-4 hover:underline" href={resolve('/(auth)/register')}>
				{m.login_register()}
			</a>
		</div>
	</form>
</Card>
