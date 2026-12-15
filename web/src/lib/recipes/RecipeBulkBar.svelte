<script lang="ts">
	import { untrack } from 'svelte';
	import type { SvelteMap } from 'svelte/reactivity';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import MultiPicker from '#lib/components/ui/multi-picker.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import {
		BULK_SETTINGS,
		exportHref,
		keepAll,
		MAX_BULK,
		MAX_EXPORT,
		settingsChange
	} from './bulk.js';
	import type { Option, RecipeSummary } from './draft.js';
	import { searchCategories, searchTags } from './lookups.js';

	type Action = '' | 'tags' | 'categories' | 'settings' | 'export' | 'delete';
	type Props = {
		/** The selected recipes: id to name. */
		selected: SvelteMap<string, string>;
		/** The recipes on the page now. */
		shown: RecipeSummary[];
		/** Ends the selection. */
		ondone: () => void;
		/** After a change, so that the list loads again. */
		onchanged: () => void;
	};
	let { selected, shown, ondone, onchanged }: Props = $props();

	let action = $state<Action>('');
	let tags = $state<Option[]>([]);
	let categories = $state<Option[]>([]);
	let settings = $state(keepAll());
	let busy = $state(false);
	let result = $state<{ tone: 'error' | 'success'; text: string } | null>(null);

	// A message about the last change goes when the choices change.
	$effect(() => {
		void [
			tags,
			categories,
			settings.public,
			settings.showNutrition,
			settings.showAssets,
			settings.locked
		];
		untrack(() => {
			if (result?.tone === 'error') result = null;
		});
	});

	const count = $derived(selected.size);
	const ids = $derived([...selected.keys()]);
	const panelId = $props.id();

	function open(next: Action) {
		action = action === next ? '' : next;
		result = null;
	}

	function selectShown() {
		for (const r of shown) {
			if (selected.size >= MAX_BULK) break;
			selected.set(r.id, r.name);
		}
	}

	function finish(text: string) {
		result = { tone: 'success', text };
		action = '';
		tags = [];
		categories = [];
		settings = keepAll();
		onchanged();
	}

	async function update() {
		const body = {
			recipeIds: ids,
			tagIds: action === 'tags' ? tags.map((t) => t.id) : undefined,
			categoryIds: action === 'categories' ? categories.map((c) => c.id) : undefined,
			settings: action === 'settings' ? settingsChange(settings) : undefined
		};
		const nothing =
			(action === 'tags' && tags.length === 0) ||
			(action === 'categories' && categories.length === 0) ||
			(action === 'settings' && Object.keys(body.settings ?? {}).length === 0);
		if (nothing) {
			result = { tone: 'error', text: m.bulk_choose_change() };
			return;
		}
		busy = true;
		const { data, error } = await api
			.POST('/api/v1/recipes/bulk/update', { body })
			.catch(() => ({ data: undefined, error: undefined }));
		busy = false;
		if (data) finish(m.bulk_changed({ count: data.count }));
		else result = { tone: 'error', text: problemMessage(error, m.bulk_failed()) };
	}

	async function remove() {
		busy = true;
		const { data, error } = await api
			.POST('/api/v1/recipes/bulk/delete', { body: { recipeIds: ids } })
			.catch(() => ({ data: undefined, error: undefined }));
		busy = false;
		if (data) {
			selected.clear();
			finish(m.bulk_deleted({ count: data.count }));
		} else result = { tone: 'error', text: problemMessage(error, m.bulk_failed()) };
	}

	const actions: { action: Exclude<Action, ''>; label: () => string }[] = [
		{ action: 'tags', label: m.bulk_add_tags },
		{ action: 'categories', label: m.bulk_add_categories },
		{ action: 'settings', label: m.bulk_settings },
		{ action: 'export', label: m.bulk_export },
		{ action: 'delete', label: m.bulk_delete }
	];
</script>

<section
	aria-label={m.bulk_title()}
	class="sticky bottom-0 z-20 -mx-4 grid max-h-[75vh] gap-3 overflow-y-auto border-t bg-background/95 px-4 py-3 shadow-[0_-4px_12px_-8px_rgb(0_0_0/0.2)] backdrop-blur sm:mx-0 sm:rounded-xl sm:border"
>
	{#if action !== '' && count > 0}
		<div id={panelId} class="grid gap-3">
			{#if action === 'tags'}
				<MultiPicker label={m.bulk_add_tags()} bind:values={tags} search={searchTags} />
				<p class="text-sm text-muted-foreground">{m.bulk_tags_hint()}</p>
			{:else if action === 'categories'}
				<MultiPicker
					label={m.bulk_add_categories()}
					bind:values={categories}
					search={searchCategories}
				/>
				<p class="text-sm text-muted-foreground">{m.bulk_categories_hint()}</p>
			{:else if action === 'settings'}
				<div class="grid gap-3 sm:grid-cols-2">
					{#each BULK_SETTINGS as s (s.key)}
						<Select label={s.label()} bind:value={settings[s.key]}>
							<option value="">{m.bulk_keep()}</option>
							<option value="on">{m.bulk_on()}</option>
							<option value="off">{m.bulk_off()}</option>
						</Select>
					{/each}
				</div>
				<p class="text-sm text-muted-foreground">{m.bulk_settings_hint()}</p>
			{:else if action === 'export'}
				{#if count > MAX_EXPORT}
					<Alert tone="error">{m.bulk_export_limit({ max: MAX_EXPORT })}</Alert>
				{:else}
					<p class="text-sm text-muted-foreground">{m.bulk_export_hint()}</p>
				{/if}
			{:else if action === 'delete'}
				<p class="text-sm">{m.bulk_delete_confirm()}</p>
			{/if}
			<div class="flex flex-wrap gap-2">
				{#if action === 'export'}
					{#if count <= MAX_EXPORT}
						<!-- A file from the API, not a page of the app. -->
						<!-- eslint-disable svelte/no-navigation-without-resolve -->
						<a href={exportHref(ids)} download class={buttonVariants()}>
							{m.bulk_export_download()}
						</a>
						<!-- eslint-enable svelte/no-navigation-without-resolve -->
					{/if}
				{:else if action === 'delete'}
					<Button variant="destructive" disabled={busy} onclick={remove}>
						{m.bulk_delete_yes()}
					</Button>
				{:else}
					<Button disabled={busy} onclick={update}>{m.bulk_apply()}</Button>
				{/if}
				<Button variant="outline" onclick={() => open('')}>{m.bulk_cancel()}</Button>
			</div>
		</div>
	{/if}

	{#if result}
		<div role="status">
			<Alert tone={result.tone}>{result.text}</Alert>
		</div>
	{/if}

	<div class="flex flex-wrap items-center gap-2">
		<p class="mr-auto text-sm font-medium" aria-live="polite">
			{m.bulk_selected({ count })}
			{#if count >= MAX_BULK}
				<span class="block text-xs font-normal text-muted-foreground">
					{m.bulk_limit({ max: MAX_BULK })}
				</span>
			{/if}
		</p>
		<Button variant="outline" size="sm" onclick={selectShown}>{m.bulk_select_shown()}</Button>
		<Button variant="outline" size="sm" disabled={count === 0} onclick={() => selected.clear()}>
			{m.bulk_clear()}
		</Button>
		<Button variant="ghost" size="sm" onclick={ondone}>{m.bulk_done()}</Button>
	</div>
	<div class="flex flex-wrap gap-2">
		{#each actions as a (a.action)}
			<Button
				variant={a.action === 'delete' ? 'outline' : action === a.action ? 'default' : 'outline'}
				size="sm"
				disabled={count === 0}
				aria-expanded={action === a.action}
				aria-controls={action === a.action ? panelId : undefined}
				onclick={() => open(a.action)}
			>
				{a.label()}
			</Button>
		{/each}
	</div>
</section>
