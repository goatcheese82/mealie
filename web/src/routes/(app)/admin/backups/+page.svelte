<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import { backupState, formatBytes, isZipName, type Backup } from '#lib/admin/format.js';
	import RowActions from '#lib/data/RowActions.svelte';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Card from '#lib/components/ui/card.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	let backups = $state<Backup[]>([]);
	let serverVersion = $state(0);
	let loaded = $state(false);
	let error = $state('');
	let done = $state('');
	let busy = $state<'' | 'create' | 'upload' | 'restore'>('');
	let file = $state<File | null>(null);
	let fileInput = $state<HTMLInputElement | null>(null);
	/** The name of the backup whose restore waits for a yes. */
	let confirming = $state('');

	async function load() {
		const r = await api.GET('/api/v1/admin/backups').catch(() => undefined);
		if (r?.data) {
			backups = r.data.items;
			serverVersion = r.data.databaseVersion;
			loaded = true;
		} else error = problemMessage(r?.error, m.admin_load_failed());
	}
	$effect(() => {
		if (data.user.permissions.admin) void load();
	});

	function begin(kind: typeof busy) {
		busy = kind;
		error = '';
		done = '';
	}

	async function create() {
		if (busy) return;
		begin('create');
		const r = await api.POST('/api/v1/admin/backups').catch(() => undefined);
		busy = '';
		if (!r?.data) {
			error = problemMessage(r?.error, m.error_generic());
			return;
		}
		done = m.admin_backups_created({ name: r.data.name });
		await load();
	}

	async function upload(e: SubmitEvent) {
		e.preventDefault();
		const chosen = file;
		if (busy || !chosen) return;
		if (!isZipName(chosen.name)) {
			error = m.admin_backups_not_zip();
			return;
		}
		begin('upload');
		const r = await api
			.POST('/api/v1/admin/backups/upload', {
				params: { query: { name: chosen.name } },
				// The generated type names the file as text. The serializer sends the file itself.
				body: chosen.name,
				bodySerializer: () => chosen,
				headers: { 'Content-Type': 'application/zip' }
			})
			.catch(() => undefined);
		busy = '';
		if (!r?.data) {
			error = problemMessage(r?.error, m.upload_failed());
			return;
		}
		done = m.admin_backups_uploaded({ name: r.data.name });
		file = null;
		if (fileInput) fileInput.value = '';
		await load();
	}

	async function restore(name: string) {
		if (busy) return;
		begin('restore');
		const r = await api
			.POST('/api/v1/admin/backups/{name}/restore', { params: { path: { name } } })
			.catch(() => undefined);
		busy = '';
		confirming = '';
		if (!r?.data) {
			error = problemMessage(r?.error, m.error_generic());
			return;
		}
		done = m.admin_backups_restored({ name, recipes: r.data.recipes, users: r.data.users });
		// The sessions come from the backup. Without a session there, the
		// app goes to the sign-in page.
		await invalidateAll();
		await load();
	}

	async function remove(name: string) {
		error = '';
		done = '';
		const r = await api
			.DELETE('/api/v1/admin/backups/{name}', { params: { path: { name } } })
			.catch(() => undefined);
		if (!r?.response.ok) {
			error = problemMessage(r?.error, m.error_generic());
			return;
		}
		await load();
	}

	const when = (iso: string) =>
		new Intl.DateTimeFormat(getLocale(), { dateStyle: 'medium', timeStyle: 'short' }).format(
			new Date(iso)
		);
</script>

<svelte:head><title>{m.admin_backups_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.admin_backups_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.admin_backups_intro()}</p>
</div>

{#if error}<Alert tone="error">{error}</Alert>{/if}
{#if done}<Alert tone="success">{done}</Alert>{/if}

<div class="grid gap-6 lg:grid-cols-2">
	<Card title={m.admin_backups_create_title()} description={m.admin_backups_create_intro()}>
		<Button onclick={create} disabled={busy !== ''}>
			{busy === 'create' ? m.admin_backups_creating() : m.admin_backups_create()}
		</Button>
	</Card>

	<Card title={m.admin_backups_upload_title()} description={m.admin_backups_upload_intro()}>
		<form class="flex flex-wrap items-center gap-3" onsubmit={upload}>
			<label class="grid gap-1 text-sm">
				<span class="font-medium">{m.admin_backups_file()}</span>
				<input
					bind:this={fileInput}
					type="file"
					accept=".zip,application/zip"
					class="text-sm file:mr-3 file:rounded-md file:border file:bg-background file:px-3 file:py-1.5"
					onchange={(e) => (file = e.currentTarget.files?.[0] ?? null)}
				/>
			</label>
			<Button type="submit" variant="outline" disabled={busy !== '' || !file}>
				{busy === 'upload' ? m.admin_backups_uploading() : m.admin_backups_upload()}
			</Button>
		</form>
	</Card>
</div>

<Card title={m.admin_backups_list_title()}>
	{#if !loaded && !error}
		<p class="text-sm text-muted-foreground" role="status">{m.admin_loading()}</p>
	{:else if backups.length === 0}
		<p class="text-sm text-muted-foreground">{m.admin_backups_none()}</p>
	{:else}
		<ul class="grid gap-3">
			{#each backups as b (b.name)}
				{@const state = backupState(b, serverVersion)}
				<li class="grid gap-3 rounded-md border p-3">
					<div class="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
						<div class="min-w-0">
							<p class="font-medium break-all">{b.name}</p>
							<p class="text-sm text-muted-foreground">
								{when(b.createdAt)} · {formatBytes(b.size)}
								{#if b.valid}
									· {m.admin_backups_counts({ recipes: b.recipes, users: b.users, files: b.files })}
								{/if}
							</p>
							<p class="mt-1 text-sm">
								{#if state === 'ready'}
									{m.admin_backups_ready({ version: b.version })}
								{:else if state === 'otherVersion'}
									<span class="text-destructive">
										{m.admin_backups_other_version({
											version: b.version,
											backup: b.databaseVersion,
											server: serverVersion
										})}
									</span>
								{:else}
									<span class="text-destructive">{m.admin_backups_invalid()}</span>
								{/if}
							</p>
						</div>
						<div class="flex flex-wrap items-center gap-2 md:justify-end">
							<!-- The server gives this file. It is not a page of the app. -->
							<!-- eslint-disable svelte/no-navigation-without-resolve -->
							<a
								href="/api/v1/admin/backups/{encodeURIComponent(b.name)}"
								download={b.name}
								class={buttonVariants({ variant: 'outline', size: 'sm' })}
								aria-label={m.admin_backups_download_named({ name: b.name })}
							>
								<!-- eslint-enable svelte/no-navigation-without-resolve -->
								{m.admin_backups_download()}
							</a>
							<Button
								variant="outline"
								size="sm"
								disabled={state !== 'ready' || busy !== ''}
								aria-label={m.admin_backups_restore_named({ name: b.name })}
								aria-expanded={confirming === b.name}
								onclick={() => (confirming = confirming === b.name ? '' : b.name)}
							>
								{m.admin_backups_restore()}
							</Button>
							<RowActions name={b.name} ondelete={() => remove(b.name)} />
						</div>
					</div>
					{#if confirming === b.name}
						<div class="grid gap-3 rounded-md border border-destructive/40 bg-destructive/5 p-3">
							<p class="text-sm">{m.admin_backups_restore_warning({ name: b.name })}</p>
							<div class="flex flex-wrap gap-2">
								<Button
									variant="destructive"
									disabled={busy !== ''}
									onclick={() => restore(b.name)}
								>
									{busy === 'restore' ? m.admin_backups_restoring() : m.admin_backups_restore_yes()}
								</Button>
								<Button variant="outline" disabled={busy !== ''} onclick={() => (confirming = '')}>
									{m.cancel()}
								</Button>
							</div>
						</div>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</Card>
