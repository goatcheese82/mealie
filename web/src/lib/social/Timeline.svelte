<script lang="ts">
	import ChefHat from '@lucide/svelte/icons/chef-hat';
	import CirclePlus from '@lucide/svelte/icons/circle-plus';
	import StickyNote from '@lucide/svelte/icons/sticky-note';
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import RowActions from '#lib/data/RowActions.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { typeLabel } from '#lib/planner/labels.js';
	import EventForm from './EventForm.svelte';
	import { dayText, type KindChoice, type TimelineEvent } from './marks.js';

	type Props = {
		/** Only the entries of this recipe. Without it, each entry names its recipe. */
		recipeId?: string;
		/** Only the entries of this household. Empty is all. */
		householdId?: string;
		/** Only entries of this kind. Empty is all. */
		kind?: KindChoice;
		/** The size of a page. */
		limit?: number;
		/** Shows a button for the next page. */
		more?: boolean;
		/** A new number makes the timeline load again. */
		version?: number;
		/** The text for a timeline that has nothing. */
		empty: string;
		/** After a change or a delete: "last made" of a recipe can be another day now. */
		onchanged?: () => void | Promise<void>;
	};
	let {
		recipeId,
		householdId = '',
		kind = '',
		limit = 20,
		more = true,
		version = 0,
		empty,
		onchanged
	}: Props = $props();

	let items = $state<TimelineEvent[]>([]);
	let cursor = $state<string | undefined>();
	let loaded = $state(false);
	let busy = $state(false);
	let error = $state('');
	let editing = $state('');
	// A page that comes back after the options changed is not shown.
	let run = 0;

	const icons = { made: ChefHat, note: StickyNote, created: CirclePlus };
	const who = (e: TimelineEvent) => e.user?.name ?? m.timeline_somebody();
	const title = (e: TimelineEvent) =>
		({ made: m.timeline_made, note: m.timeline_note, created: m.timeline_created })[e.kind]({
			name: who(e)
		});

	async function page(next?: string) {
		const mine = ++run;
		busy = true;
		error = '';
		const result = await api
			.GET('/api/v1/timeline', {
				params: {
					query: {
						recipeId,
						householdId: householdId || undefined,
						kinds: kind ? [kind] : undefined,
						limit,
						cursor: next
					}
				}
			})
			.catch(() => undefined);
		if (mine !== run) return;
		busy = false;
		if (result?.data) {
			items = next ? [...items, ...result.data.items] : result.data.items;
			cursor = result.data.nextCursor;
			loaded = true;
		} else error = problemMessage(result?.error, m.timeline_load_failed());
	}

	/** Reads the timeline again from the start. */
	function reload() {
		editing = '';
		return page();
	}

	$effect(() => {
		void [recipeId, householdId, kind, limit, version];
		void reload();
	});

	async function remove(e: TimelineEvent) {
		error = '';
		const result = await api
			.DELETE('/api/v1/timeline/{id}', { params: { path: { id: e.id } } })
			.catch(() => undefined);
		if (result?.response.ok) {
			items = items.filter((it) => it.id !== e.id);
			void onchanged?.();
		} else error = problemMessage(result?.error, m.error_generic());
	}
</script>

{#if error}<Alert tone="error">{error}</Alert>{/if}
{#if loaded}
	{#if items.length === 0}
		<p class="text-sm text-muted-foreground">{empty}</p>
	{:else}
		<ol class="grid gap-4">
			{#each items as e (e.kind + e.id)}
				{@const Icon = icons[e.kind]}
				<li class="grid gap-2">
					<div class="flex items-start gap-3">
						<span
							class="mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-full bg-secondary"
							aria-hidden="true"
						>
							<Icon class="size-4" />
						</span>
						<div class="min-w-0 flex-1">
							{#if !recipeId}
								<a
									href={resolve('/(app)/recipe/[slug]', { slug: e.recipe.slug })}
									class="font-medium break-words text-primary underline-offset-4 hover:underline"
								>
									{e.recipe.name}
								</a>
							{/if}
							<p class={recipeId ? 'font-medium' : 'text-sm'}>
								<span>{title(e)}</span>
								{#if e.meal}
									<span class="rounded-full bg-secondary px-2 py-0.5 text-xs font-normal">
										{typeLabel[e.meal]()}
									</span>
								{/if}
							</p>
							<p class="text-sm text-muted-foreground">
								<time datetime={e.happenedAt}>{dayText(e.happenedAt, getLocale())}</time>
								· {e.household.name}
							</p>
							{#if e.message}
								<p class="mt-1 text-sm break-words whitespace-pre-line">{e.message}</p>
							{/if}
						</div>
						{#if e.canEdit && editing !== e.id}
							<div class="flex flex-wrap items-center justify-end gap-2">
								<RowActions
									name={m.timeline_entry_of({
										name: e.recipe.name,
										day: dayText(e.happenedAt, getLocale())
									})}
									onedit={() => (editing = e.id)}
									ondelete={() => remove(e)}
								/>
							</div>
						{/if}
					</div>
					{#if editing === e.id}
						<EventForm
							recipeId={e.recipe.id}
							event={e}
							onsaved={async () => {
								await reload();
								await onchanged?.();
							}}
							oncancel={() => (editing = '')}
						/>
					{/if}
				</li>
			{/each}
		</ol>
		{#if more && cursor}
			<div>
				<Button variant="outline" disabled={busy} onclick={() => page(cursor)}>
					{m.timeline_more()}
				</Button>
			</div>
		{/if}
	{/if}
{:else if !error}
	<p class="text-sm text-muted-foreground" role="status">{m.timeline_loading()}</p>
{/if}
