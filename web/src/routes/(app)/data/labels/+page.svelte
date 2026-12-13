<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import DataList from '#lib/data/DataList.svelte';
	import { PagedList } from '#lib/data/paged-list.svelte.js';
	import { canOrganize } from '#lib/data/permissions.js';
	import RowActions from '#lib/data/RowActions.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	type Label = components['schemas']['LabelOut'];

	let { data }: PageProps = $props();
	const editable = $derived(canOrganize(data.user));

	const list = new PagedList<Label>(
		async (q, cursor) =>
			(await api.GET('/api/v1/labels', { params: { query: { q: q || undefined, cursor } } })).data
	);
	const blank = () => ({ id: '', name: '', color: '#959595' });
	let draft = $state(blank());
	let editing = $state<Label | null>(null);
	let error = $state('');

	$effect(() => {
		void list.reload();
	});

	async function create(e: SubmitEvent) {
		e.preventDefault();
		const { response, error: err } = await api.POST('/api/v1/labels', {
			body: { name: draft.name, color: draft.color }
		});
		error = response.ok ? '' : problemMessage(err, m.error_generic());
		if (!response.ok) return;
		draft = blank();
		await list.reload();
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!editing) return;
		const { response, error: err } = await api.PUT('/api/v1/labels/{id}', {
			params: { path: { id: editing.id } },
			body: { name: editing.name, color: editing.color }
		});
		error = response.ok ? '' : problemMessage(err, m.error_generic());
		if (!response.ok) return;
		editing = null;
		await list.reload();
	}

	async function remove(id: string) {
		await api.DELETE('/api/v1/labels/{id}', { params: { path: { id } } });
		await list.reload();
	}
</script>

<svelte:head><title>{m.data_labels()} · {m.app_name()}</title></svelte:head>

{#snippet colorInput(target: { color: string })}
	<label class="grid gap-1.5 text-sm font-medium">
		{m.data_color()}
		<input type="color" class="h-9 w-16 rounded-md border border-input" bind:value={target.color} />
	</label>
{/snippet}

{#if editable}
	<Card title={m.data_add_label()} description={m.data_labels_description()}>
		<form class="flex max-w-md flex-wrap items-end gap-2" onsubmit={create}>
			<Field
				class="flex-1"
				label={m.data_name()}
				bind:value={draft.name}
				maxlength={128}
				required
			/>
			{@render colorInput(draft)}
			<Button type="submit">{m.data_add()}</Button>
		</form>
	</Card>
{/if}

<Card title={m.data_labels()}>
	{#if error}<div class="mb-3"><Alert tone="error">{error}</Alert></div>{/if}
	<DataList {list}>
		{#snippet row(item: Label)}
			{#if editing?.id === item.id}
				<form class="flex flex-wrap items-end gap-2" onsubmit={save}>
					<Field
						class="min-w-48 flex-1"
						label={m.data_name()}
						bind:value={editing.name}
						maxlength={128}
						required
					/>
					{@render colorInput(editing)}
					<Button type="submit" size="sm">{m.data_save()}</Button>
					<Button variant="outline" size="sm" onclick={() => (editing = null)}>{m.cancel()}</Button>
				</form>
			{:else}
				<div class="flex flex-wrap items-center gap-3">
					<span
						class="size-4 shrink-0 rounded-full border"
						style:background-color={item.color}
						aria-hidden="true"
					></span>
					<span class="min-w-0 flex-1 basis-full font-medium sm:basis-0">{item.name}</span>
					{#if editable}
						<RowActions
							name={item.name}
							onedit={() => (editing = { ...item })}
							ondelete={() => remove(item.id)}
						/>
					{/if}
				</div>
			{/if}
		{/snippet}
	</DataList>
</Card>
