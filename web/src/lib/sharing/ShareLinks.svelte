<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import { session } from '#lib/auth/session.svelte.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import CopyField from '#lib/components/ui/copy-field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { dayText } from '#lib/social/marks.js';

	type Link = components['schemas']['ShareLinkOut'];
	type Props = {
		recipeId: string;
		recipeSlug: string;
		/** The setting "public" of the recipe. */
		isPublic: boolean;
		onclose: () => void;
	};
	let { recipeId, recipeSlug, isPublic, onclose }: Props = $props();

	let links = $state<Link[]>([]);
	let loading = $state(true);
	let error = $state('');
	let days = $state('30');
	let busy = $state(false);
	// The address of the public page. It is empty when the recipe has none:
	// the recipe is not public, or its household is private.
	let publicUrl = $state('');
	const titleId = $props.id();
	const day = (iso: string) => dayText(iso, getLocale());

	$effect(() => {
		const id = recipeId;
		loading = true;
		error = '';
		void api
			.GET('/api/v1/share-links', { params: { query: { recipeId: id } } })
			.catch(() => undefined)
			.then((r) => {
				if (id !== recipeId) return;
				loading = false;
				if (r?.data) links = r.data.items;
				else error = m.share_load_failed();
			});
	});

	$effect(() => {
		publicUrl = '';
		const group = session.user?.group.slug;
		const slug = recipeSlug;
		if (!isPublic || !group) return;
		// The server knows if the household of the recipe is private.
		void api
			.GET('/api/v1/public/groups/{group}/recipes/{slug}', { params: { path: { group, slug } } })
			.catch(() => undefined)
			.then((r) => {
				if (r?.data && slug === recipeSlug) {
					publicUrl =
						location.origin + resolve('/(public)/g/[group]/r/[slug]', { group, slug: r.data.slug });
				}
			});
	});

	async function create() {
		busy = true;
		error = '';
		const r = await api
			.POST('/api/v1/share-links', { body: { recipeId, days: Number(days) } })
			.catch(() => undefined);
		busy = false;
		if (r?.data) links = [...links, r.data];
		else error = problemMessage(r?.error, m.error_generic());
	}

	async function remove(link: Link) {
		error = '';
		const r = await api
			.DELETE('/api/v1/share-links/{id}', { params: { path: { id: link.id } } })
			.catch(() => undefined);
		// 404: another person deleted it first.
		if (r?.response.ok || r?.response.status === 404) links = links.filter((l) => l.id !== link.id);
		else error = problemMessage(r?.error, m.error_generic());
	}
</script>

<section aria-labelledby={titleId} class="grid gap-4 rounded-xl border bg-card p-5">
	<div class="flex flex-wrap items-start gap-2">
		<h2 id={titleId} class="mr-auto text-lg font-semibold">{m.share_title()}</h2>
		<Button variant="outline" size="sm" onclick={onclose}>{m.share_close()}</Button>
	</div>
	<p class="text-sm text-muted-foreground">{m.share_intro()}</p>
	{#if error}<Alert tone="error">{error}</Alert>{/if}

	{#if loading}
		<p class="text-sm text-muted-foreground">{m.share_loading()}</p>
	{:else if links.length === 0}
		<p class="text-sm text-muted-foreground">{m.share_none()}</p>
	{:else}
		<ul class="grid gap-4">
			{#each links as link (link.id)}
				<li class="grid gap-1.5">
					<CopyField label={m.share_link_label({ date: day(link.expiresAt) })} value={link.url} />
					<div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
						<span class="mr-auto">
							{link.createdBy
								? m.share_made_by({ name: link.createdBy.name, date: day(link.createdAt) })
								: m.share_made_on({ date: day(link.createdAt) })}
						</span>
						<Button
							variant="outline"
							size="sm"
							aria-label={m.share_delete_named({ date: day(link.expiresAt) })}
							onclick={() => remove(link)}
						>
							{m.share_delete()}
						</Button>
					</div>
				</li>
			{/each}
		</ul>
	{/if}

	<form
		class="flex flex-wrap items-end gap-3"
		onsubmit={(e) => {
			e.preventDefault();
			void create();
		}}
	>
		<Select label={m.share_days()} bind:value={days} class="w-44">
			<option value="1">{m.share_days_1()}</option>
			{#each [7, 30, 90] as n (n)}
				<option value={String(n)}>{m.share_days_n({ days: n })}</option>
			{/each}
			<option value="365">{m.share_days_year()}</option>
		</Select>
		<Button type="submit" disabled={busy || loading}>{m.share_create()}</Button>
	</form>

	<div class="grid gap-1.5 border-t pt-4">
		{#if publicUrl}
			<CopyField label={m.share_public_label()} value={publicUrl} />
			<p class="text-xs text-muted-foreground">{m.share_public_hint()}</p>
		{:else}
			<p class="text-xs text-muted-foreground">{m.share_not_public_hint()}</p>
		{/if}
	</div>
</section>
