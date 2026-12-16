<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import { formatBytes } from '#lib/admin/format.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	type Storage = components['schemas']['StorageOut'];

	let { data }: PageProps = $props();

	let storage = $state<Storage | null>(null);
	let error = $state('');
	let cleaning = $state(false);
	let cleaned = $state('');

	async function load() {
		const r = await api.GET('/api/v1/admin/maintenance').catch(() => undefined);
		if (r?.data) storage = r.data;
		else error = problemMessage(r?.error, m.admin_load_failed());
	}
	$effect(() => {
		if (data.user.permissions.admin) void load();
	});

	async function clean() {
		if (cleaning) return;
		cleaning = true;
		error = '';
		cleaned = '';
		const r = await api.POST('/api/v1/admin/maintenance/clean').catch(() => undefined);
		cleaning = false;
		if (!r?.data) {
			error = problemMessage(r?.error, m.error_generic());
			return;
		}
		cleaned = m.admin_maintenance_cleaned({
			folders: r.data.orphanFolders,
			uploads: r.data.staleUploads,
			size: formatBytes(r.data.bytes)
		});
		await load();
	}
</script>

<svelte:head><title>{m.admin_maintenance_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.admin_maintenance_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.admin_maintenance_intro()}</p>
</div>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if storage}
	<Card title={m.admin_maintenance_storage()}>
		<dl class="grid grid-cols-1 gap-3 text-sm sm:grid-cols-2 lg:grid-cols-4">
			{#each [[m.admin_maintenance_data(), storage.dataBytes], [m.admin_maintenance_recipes(), storage.recipeBytes], [m.admin_maintenance_imports(), storage.importBytes], [m.admin_maintenance_backups(), storage.backupBytes]] as [label, bytes] (label)}
				<div class="rounded-md border p-3">
					<dt class="text-muted-foreground">{label}</dt>
					<dd class="text-xl font-semibold">{formatBytes(Number(bytes))}</dd>
				</div>
			{/each}
		</dl>
	</Card>

	<Card title={m.admin_maintenance_clean_title()} description={m.admin_maintenance_clean_intro()}>
		<ul class="grid gap-1 text-sm">
			<li>
				{m.admin_maintenance_orphans({
					count: storage.orphanFolders,
					size: formatBytes(storage.orphanBytes)
				})}
			</li>
			<li>
				{m.admin_maintenance_stale({
					count: storage.staleUploads,
					size: formatBytes(storage.staleBytes)
				})}
			</li>
		</ul>
		<div class="mt-4 flex flex-wrap items-center gap-3">
			<Button
				onclick={clean}
				disabled={cleaning || storage.orphanFolders + storage.staleUploads === 0}
			>
				{m.admin_maintenance_clean()}
			</Button>
			{#if storage.orphanFolders + storage.staleUploads === 0 && !cleaned}
				<span class="text-sm text-muted-foreground">{m.admin_maintenance_nothing()}</span>
			{/if}
		</div>
		{#if cleaned}<div class="mt-3"><Alert tone="success">{cleaned}</Alert></div>{/if}
	</Card>
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.admin_loading()}</p>
{/if}
