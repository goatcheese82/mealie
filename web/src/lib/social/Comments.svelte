<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import RowActions from '#lib/data/RowActions.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Markdown from '#lib/recipes/Markdown.svelte';
	import { dayText, type RecipeComment } from './marks.js';

	type Props = {
		recipeId: string;
		/** The recipe takes no new comments. The old ones stay. */
		off: boolean;
	};
	let { recipeId, off }: Props = $props();

	let items = $state<RecipeComment[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let text = $state('');
	let busy = $state(false);
	// The comment that the person changes, and its new text.
	let editing = $state('');
	let editText = $state('');
	let editError = $state('');

	const writer = (c: RecipeComment) => c.user?.name ?? m.timeline_somebody();

	async function load(id: string) {
		const result = await api
			.GET('/api/v1/comments', { params: { query: { recipeId: id } } })
			.catch(() => undefined);
		// The person went to another recipe while this one loaded.
		if (id !== recipeId) return;
		if (result?.data) {
			items = result.data.items;
			loaded = true;
		} else error = problemMessage(result?.error, m.comments_load_failed());
	}
	$effect(() => {
		loaded = false;
		error = '';
		void load(recipeId);
	});

	async function add(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (text.trim() === '') {
			error = m.comments_error_empty();
			return;
		}
		busy = true;
		const result = await api
			.POST('/api/v1/recipes/{id}/comments', { params: { path: { id: recipeId } }, body: { text } })
			.catch(() => undefined);
		busy = false;
		if (result?.data) {
			items = [...items, result.data];
			text = '';
		} else error = problemMessage(result?.error, m.error_generic());
	}

	async function save(e: SubmitEvent, c: RecipeComment) {
		e.preventDefault();
		editError = '';
		if (editText.trim() === '') {
			editError = m.comments_error_empty();
			return;
		}
		const result = await api
			.PUT('/api/v1/comments/{id}', { params: { path: { id: c.id } }, body: { text: editText } })
			.catch(() => undefined);
		const saved = result?.data;
		if (saved) {
			items = items.map((it) => (it.id === saved.id ? saved : it));
			editing = '';
		} else editError = problemMessage(result?.error, m.error_generic());
	}

	async function remove(c: RecipeComment) {
		error = '';
		const result = await api
			.DELETE('/api/v1/comments/{id}', { params: { path: { id: c.id } } })
			.catch(() => undefined);
		if (result?.response.ok) items = items.filter((it) => it.id !== c.id);
		else error = problemMessage(result?.error, m.error_generic());
	}
</script>

<section aria-labelledby="comments-title" class="grid max-w-3xl gap-3">
	<h2 id="comments-title" class="text-lg font-semibold">{m.comments_title()}</h2>
	{#if loaded}
		{#if items.length === 0}
			<p class="text-sm text-muted-foreground">{m.comments_empty()}</p>
		{:else}
			<ul class="grid gap-3">
				{#each items as c (c.id)}
					<li class="grid gap-2 rounded-xl border bg-card p-4">
						<div class="flex flex-wrap items-center gap-x-3 gap-y-2">
							<p class="mr-auto text-sm">
								<span class="font-medium">{writer(c)}</span>
								<span class="text-muted-foreground">
									· <time datetime={c.createdAt}>{dayText(c.createdAt, getLocale())}</time>
									{#if c.updatedAt !== c.createdAt}· {m.comments_edited()}{/if}
								</span>
							</p>
							{#if c.canDelete && editing !== c.id}
								<div class="flex flex-wrap items-center gap-2">
									<RowActions
										name={m.comments_of({ name: writer(c) })}
										onedit={c.canEdit
											? () => {
													editing = c.id;
													editText = c.text;
													editError = '';
												}
											: undefined}
										ondelete={() => remove(c)}
									/>
								</div>
							{/if}
						</div>
						{#if editing === c.id}
							<form
								class="grid gap-3"
								onsubmit={(e) => save(e, c)}
								oninput={() => (editError = '')}
								novalidate
							>
								<Textarea
									label={m.comments_yours()}
									hideLabel
									bind:value={editText}
									rows={3}
									maxlength={5000}
								/>
								{#if editError}<Alert tone="error">{editError}</Alert>{/if}
								<div class="flex flex-wrap gap-2">
									<Button type="submit" size="sm">{m.data_save()}</Button>
									<Button variant="outline" size="sm" onclick={() => (editing = '')}>
										{m.cancel()}
									</Button>
								</div>
							</form>
						{:else}
							<Markdown text={c.text} class="text-sm" />
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
		{#if error}<Alert tone="error">{error}</Alert>{/if}
		{#if off}
			<p class="text-sm text-muted-foreground">{m.comments_off()}</p>
		{:else}
			<form class="grid gap-3" onsubmit={add} oninput={() => (error = '')} novalidate>
				<Textarea
					label={m.comments_yours()}
					hint={m.comments_hint()}
					bind:value={text}
					rows={3}
					maxlength={5000}
				/>
				<div><Button type="submit" disabled={busy}>{m.comments_add()}</Button></div>
			</form>
		{/if}
	{:else if error}
		<Alert tone="error">{error}</Alert>
	{:else}
		<p class="text-sm text-muted-foreground" role="status">{m.comments_loading()}</p>
	{/if}
</section>
