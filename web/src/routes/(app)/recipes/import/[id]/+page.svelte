<script lang="ts">
	import { goto, invalidateAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import {
		RETRY_KEY,
		appName,
		itemSource,
		parseBatchEvent,
		retryText,
		settled,
		type ImportBatch,
		type ImportError,
		type ImportItem,
		type ItemWarning
	} from '#lib/recipes/import.js';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const stateText: Record<ImportItem['status'], () => string> = {
		pending: m.import_item_pending,
		running: m.import_item_running,
		done: m.import_item_done,
		failed: m.import_item_failed
	};
	const errorText: Record<ImportError, () => string> = {
		bad_url: m.import_error_bad_url,
		blocked: m.import_error_blocked,
		no_recipe: m.import_error_no_recipe,
		too_large: m.import_error_too_large,
		fetch_failed: m.import_error_fetch_failed,
		invalid_recipe: m.import_error_invalid_recipe,
		user_gone: m.import_error_user_gone,
		interrupted: m.import_error_interrupted,
		internal: m.import_error_internal,
		ai_off: m.import_error_ai_off,
		ai_failed: m.import_error_ai_failed,
		ai_rate_limited: m.import_error_ai_rate_limited,
		ai_bad_answer: m.import_error_ai_bad_answer,
		bad_file: m.import_error_bad_file,
		tool_missing: m.import_error_tool_missing,
		video_failed: m.import_error_video_failed,
		video_too_long: m.import_error_video_too_long,
		video_no_text: m.import_error_video_no_text
	};
	const warningText: Record<ItemWarning, () => string> = {
		no_recipe_data: m.import_warning_no_recipe_data,
		image_failed: m.import_warning_image_failed,
		made_by_ai: m.import_warning_made_by_ai
	};

	/** What the item is, with its kind when it is not a web page. */
	function source(item: ImportItem): string {
		const text = itemSource(item);
		if (item.kind === 'video') return m.import_kind_video({ url: text });
		if (item.kind === 'images') return m.import_kind_images({ names: text });
		if (item.kind === 'document') return m.import_kind_document({ name: text });
		if (item.kind === 'app') return m.import_kind_app({ name: text });
		return text;
	}

	// The newest state from the server's events. The loaded batch is the start.
	let live = $state<ImportBatch | undefined>();
	const batch = $derived(live?.id === data.batch.id ? live : data.batch);
	const count = $derived(settled(batch));
	const retry = $derived(retryText(batch));
	// The recipe of an import that has one item. The page then offers the recipe, not the list of recipes.
	const only = $derived(batch.items.length === 1 ? batch.items[0].recipe : undefined);
	// The batch was deleted while this page showed it.
	let gone = $state(false);
	// The events stopped, so the page possibly shows an old state.
	let lost = $state(false);
	let confirming = $state(false);
	let error = $state('');
	const title = $derived(
		batch.source ? m.import_batch_title_app({ app: appName(batch.source) }) : m.import_batch_title()
	);

	const fmt = (d: string) =>
		new Date(d).toLocaleString(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });

	function why(item: ImportItem): string {
		if (item.error === 'fetch_failed' && item.httpStatus) {
			return m.import_error_fetch_failed_status({ status: item.httpStatus });
		}
		if (item.error === 'ai_failed' && item.httpStatus) {
			return m.import_error_ai_failed_status({ status: item.httpStatus });
		}
		return item.error ? errorText[item.error]() : '';
	}

	$effect(() => {
		const start = data.batch;
		if (start.finished) return;
		const source = new EventSource(
			`/api/v1/recipes/import/batches/${encodeURIComponent(start.id)}/events`
		);
		source.addEventListener('progress', (e: MessageEvent) => {
			const next = parseBatchEvent(e.data);
			if (!next) return;
			live = next;
			lost = false;
			// The server ends the events of a complete batch. A browser would connect again.
			if (next.finished) source.close();
		});
		source.addEventListener('gone', () => {
			gone = true;
			source.close();
		});
		source.onopen = () => (lost = false);
		// The browser connects again by itself, unless the server refused the connection.
		source.onerror = () => (lost = true);
		return () => source.close();
	});

	async function reload() {
		lost = false;
		live = undefined;
		await invalidateAll();
	}

	async function remove() {
		error = '';
		const result = await api
			.DELETE('/api/v1/recipes/import/batches/{id}', { params: { path: { id: batch.id } } })
			.catch(() => undefined);
		// 404: another person of the household removed it.
		if (!result?.response.ok && result?.response.status !== 404) {
			error = problemMessage(result?.error, m.error_generic());
			confirming = false;
			return;
		}
		await goto(resolve('/(app)/recipes/import'));
	}

	async function tryAgain() {
		try {
			sessionStorage.setItem(RETRY_KEY, retry);
		} catch {
			// Without storage the import page starts empty.
		}
		await goto(resolve('/(app)/recipes/import'));
	}
</script>

<svelte:head><title>{title} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{title}</h1>
	<p class="mt-1 text-sm text-muted-foreground">
		{m.import_batch_started({ date: fmt(batch.createdAt) })}
	</p>
</div>

{#if gone}
	<Alert>{m.import_batch_gone()}</Alert>
	<div class="flex flex-wrap gap-3">
		<a href={resolve('/(app)/recipes')} class={buttonVariants()}>{m.import_batch_recipes()}</a>
		<a href={resolve('/(app)/recipes/import')} class={buttonVariants({ variant: 'outline' })}>
			{m.import_batch_more()}
		</a>
	</div>
{:else}
	<Card>
		<div class="grid gap-4">
			<progress
				class="h-2 w-full appearance-none overflow-hidden rounded-full bg-muted [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:bg-muted [&::-webkit-progress-value]:bg-primary [&::-webkit-progress-value]:transition-all"
				max={batch.total}
				value={count}
				aria-label={m.import_batch_progress_label()}
			></progress>
			<!-- The text is always in the page, so a screen reader hears when it changes. -->
			<div role="status" class="grid gap-1 text-sm">
				<p class="font-medium">{m.import_batch_progress({ count, total: batch.total })}</p>
				<p class="text-muted-foreground">
					{batch.finished
						? m.import_batch_finished({ done: batch.done, failed: batch.failed })
						: m.import_batch_working()}
				</p>
			</div>

			{#if lost && !batch.finished}
				<Alert tone="error">
					<span>{m.import_batch_lost()}</span>
					<button type="button" class="ml-1 font-medium underline" onclick={reload}>
						{m.import_batch_reload()}
					</button>
				</Alert>
			{/if}
			{#if error}<Alert tone="error">{error}</Alert>{/if}

			<div class="flex flex-wrap items-center gap-3">
				{#if confirming}
					<span class="text-sm">
						{batch.finished ? m.import_batch_remove_confirm() : m.import_batch_stop_confirm()}
					</span>
					<Button variant="destructive" onclick={remove}>
						{batch.finished ? m.import_batch_remove() : m.import_batch_stop()}
					</Button>
					<Button variant="outline" onclick={() => (confirming = false)}>{m.cancel()}</Button>
				{:else}
					{#if only}
						<a href={resolve('/(app)/recipe/[slug]', { slug: only.slug })} class={buttonVariants()}>
							{m.import_open()}
						</a>
						<a
							href={resolve('/(app)/recipe/[slug]/edit', { slug: only.slug })}
							class={buttonVariants({ variant: 'outline' })}
						>
							{m.import_edit()}
						</a>
					{:else}
						<a href={resolve('/(app)/recipes')} class={buttonVariants()}>
							{m.import_batch_recipes()}
						</a>
					{/if}
					{#if batch.finished && retry}
						<Button variant="outline" onclick={tryAgain}>{m.import_batch_retry()}</Button>
					{/if}
					<a href={resolve('/(app)/recipes/import')} class={buttonVariants({ variant: 'outline' })}>
						{m.import_batch_more()}
					</a>
					<Button variant="outline" onclick={() => (confirming = true)}>
						{batch.finished ? m.import_batch_remove() : m.import_batch_stop()}
					</Button>
				{/if}
			</div>
		</div>
	</Card>

	<Card title={m.import_batch_items()}>
		<ol class="grid gap-3">
			{#each batch.items as item (item.id)}
				<li class="grid gap-1 border-b pb-3 text-sm last:border-b-0 last:pb-0">
					<div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
						<span
							class={cn(
								'rounded-md border px-2 py-0.5 text-xs font-medium',
								item.status === 'done' &&
									'border-emerald-600/30 bg-emerald-600/10 text-emerald-800 dark:text-emerald-300',
								item.status === 'failed' &&
									'border-destructive/40 bg-destructive/10 text-destructive',
								item.status === 'running' && 'bg-accent',
								item.status === 'pending' && 'text-muted-foreground'
							)}
						>
							{stateText[item.status]()}
						</span>
						{#if item.recipe}
							<a
								href={resolve('/(app)/recipe/[slug]', { slug: item.recipe.slug })}
								class="font-medium text-primary underline-offset-4 hover:underline"
							>
								{item.recipe.name}
							</a>
						{/if}
					</div>
					<!-- A saved recipe of an app shows its name already. -->
					{#if item.kind !== 'app' || !item.recipe}
						<p
							class={cn(
								'text-xs break-all text-muted-foreground',
								item.kind === 'url' && 'font-mono'
							)}
						>
							{source(item)}
						</p>
					{/if}
					{#if item.status === 'failed'}
						<p class="text-destructive">{why(item)}</p>
					{:else if item.status === 'done' && !item.recipe}
						<p class="text-muted-foreground">{m.import_item_deleted()}</p>
					{/if}
					{#if item.warnings.length > 0}
						<ul class="grid list-disc gap-1 pl-5 text-muted-foreground">
							{#each item.warnings as warning (warning)}
								<li>{warningText[warning]()}</li>
							{/each}
						</ul>
					{/if}
				</li>
			{/each}
		</ol>
	</Card>
{/if}
