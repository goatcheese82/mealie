<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import { formatBytes, isPublicBaseUrl, signInText } from '#lib/admin/format.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { PageProps } from './$types';

	type About = components['schemas']['AboutOut'];

	const signIn = (a: About) => signInText(a.signInMethods, a.oidcProvider);

	let { data }: PageProps = $props();

	let about = $state<About | null>(null);
	let error = $state('');
	// The address of the admin, until they write another one.
	let email = $derived(data.user.email);
	let sending = $state(false);
	let sent = $state<{ tone: 'error' | 'success'; text: string } | null>(null);

	$effect(() => {
		if (!data.user.permissions.admin) return;
		void api
			.GET('/api/v1/admin/about')
			.catch(() => undefined)
			.then((r) => {
				if (r?.data) about = r.data;
				else error = problemMessage(r?.error, m.admin_load_failed());
			});
	});

	const number = (n: number) => n.toLocaleString(getLocale());

	// The checks of the configuration, with what to do when one fails.
	const checks = $derived(
		about
			? [
					{
						ok: isPublicBaseUrl(about.baseUrl),
						label: m.admin_check_base_url(),
						fix: m.admin_check_base_url_fix()
					},
					{
						ok: about.baseUrl.startsWith('https://'),
						label: m.admin_check_https(),
						fix: m.admin_check_https_fix()
					},
					{ ok: about.emailEnabled, label: m.admin_check_email(), fix: m.admin_check_email_fix() },
					{ ok: about.aiModels.text !== '', label: m.admin_check_ai(), fix: m.admin_check_ai_fix() }
				]
			: []
	);

	async function testEmail(e: SubmitEvent) {
		e.preventDefault();
		if (sending) return;
		sending = true;
		sent = null;
		const r = await api
			.POST('/api/v1/admin/email-test', { body: { email: email.trim() } })
			.catch(() => undefined);
		sending = false;
		if (!r?.data) sent = { tone: 'error', text: problemMessage(r?.error, m.error_generic()) };
		else if (r.data.ok)
			sent = { tone: 'success', text: m.admin_email_sent({ email: email.trim() }) };
		else sent = { tone: 'error', text: m.admin_email_failed({ error: r.data.error }) };
	}
</script>

<svelte:head><title>{m.admin_about_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.admin_about_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.admin_about_intro()}</p>
</div>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if about}
	<Card title={m.admin_checks_title()} description={m.admin_checks_intro()}>
		<ul class="grid gap-3">
			{#each checks as check (check.label)}
				<li class="grid gap-0.5 text-sm">
					<p class="font-medium">
						{check.label}
						<span class={check.ok ? 'text-green-700 dark:text-green-400' : 'text-destructive'}>
							{check.ok ? m.admin_check_ok() : m.admin_check_not_ok()}
						</span>
					</p>
					{#if !check.ok}<p class="text-muted-foreground">{check.fix}</p>{/if}
				</li>
			{/each}
		</ul>
	</Card>

	<Card title={m.admin_server_title()}>
		<dl class="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
			<dt class="text-muted-foreground">{m.admin_version()}</dt>
			<dd>{about.version}</dd>
			<dt class="text-muted-foreground">{m.admin_base_url()}</dt>
			<dd class="break-all">{about.baseUrl}</dd>
			<dt class="text-muted-foreground">{m.admin_database()}</dt>
			<dd>
				{m.admin_database_value({
					version: about.databaseVersion,
					size: formatBytes(about.databaseBytes)
				})}
			</dd>
			<dt class="text-muted-foreground">{m.admin_go()}</dt>
			<dd>{about.goVersion}</dd>
			<dt class="text-muted-foreground">{m.admin_data_dir()}</dt>
			<dd class="break-all">{about.dataDir}</dd>
			<dt class="text-muted-foreground">{m.admin_time_zone()}</dt>
			<dd>{about.timeZone}</dd>
			<dt class="text-muted-foreground">{m.admin_signup()}</dt>
			<dd>{about.allowSignup ? m.admin_signup_open() : m.admin_signup_invite()}</dd>
			<dt class="text-muted-foreground">{m.admin_sign_in()}</dt>
			<dd>{signIn(about)}</dd>
			<dt class="text-muted-foreground">{m.admin_allow_hosts()}</dt>
			<dd class="break-all">{about.httpAllowHosts.join(', ') || m.admin_none()}</dd>
			<dt class="text-muted-foreground">{m.admin_notifier_services()}</dt>
			<dd class="break-all">{about.notifierServices.join(', ') || m.admin_all()}</dd>
			<dt class="text-muted-foreground">{m.admin_ai_text()}</dt>
			<dd>{about.aiModels.text || m.admin_off()}</dd>
			<dt class="text-muted-foreground">{m.admin_ai_image()}</dt>
			<dd>{about.aiModels.image || m.admin_off()}</dd>
			<dt class="text-muted-foreground">{m.admin_ai_audio()}</dt>
			<dd>{about.aiModels.audio || m.admin_off()}</dd>
		</dl>
	</Card>

	<Card title={m.admin_statistics_title()}>
		<dl class="grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
			{#each [[m.admin_stat_recipes(), about.statistics.recipes], [m.admin_stat_users(), about.statistics.users], [m.admin_stat_groups(), about.statistics.groups], [m.admin_stat_households(), about.statistics.households], [m.admin_stat_categories(), about.statistics.categories], [m.admin_stat_tags(), about.statistics.tags], [m.admin_stat_tools(), about.statistics.tools], [m.admin_stat_foods(), about.statistics.foods], [m.admin_stat_units(), about.statistics.units], [m.admin_stat_cookbooks(), about.statistics.cookbooks], [m.admin_stat_meals(), about.statistics.mealPlanEntries], [m.admin_stat_lists(), about.statistics.shoppingLists], [m.admin_stat_comments(), about.statistics.comments]] as [label, value] (label)}
				<div class="rounded-md border p-3">
					<dt class="text-muted-foreground">{label}</dt>
					<dd class="text-xl font-semibold">{number(Number(value))}</dd>
				</div>
			{/each}
		</dl>
	</Card>

	<Card title={m.admin_email_title()} description={m.admin_email_intro()}>
		{#if about.emailEnabled}
			<form class="grid gap-3 sm:max-w-md" onsubmit={testEmail} novalidate>
				<Field label={m.admin_email_to()} bind:value={email} type="email" maxlength={254} />
				<div><Button type="submit" disabled={sending}>{m.admin_email_send()}</Button></div>
				{#if sent}<Alert tone={sent.tone}>{sent.text}</Alert>{/if}
			</form>
		{:else}
			<p class="text-sm text-muted-foreground">{m.admin_check_email_fix()}</p>
		{/if}
	</Card>
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.admin_loading()}</p>
{/if}
