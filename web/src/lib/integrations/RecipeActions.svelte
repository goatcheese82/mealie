<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { type ActionRecipe, fillActionUrl, isWebAddress, shareLinkFields } from './action-url.js';
	import { problemText } from './send-result.js';

	type Action = components['schemas']['RecipeActionOut'];
	type Props = {
		actions: Action[];
		recipe: ActionRecipe & { name: string };
		/** How many times the person makes the recipe, as the page shows it. */
		scale: number;
		/** True when the person can make and change actions. */
		canEdit: boolean;
		onclose: () => void;
	};
	let { actions, recipe, scale, canEdit, onclose }: Props = $props();

	const titleId = $props.id();
	let busy = $state('');
	let message = $state<{ tone: 'error' | 'success'; text: string } | null>(null);

	/** Makes the share links that the address of an action asks for. */
	async function makeShareLinks(url: string): Promise<Record<string, string> | undefined> {
		const links: Record<string, string> = {};
		for (const { field, days } of shareLinkFields(url)) {
			const r = await api
				.POST('/api/v1/share-links', { body: { recipeId: recipe.id, days } })
				.catch(() => undefined);
			if (!r?.data) {
				message = { tone: 'error', text: problemMessage(r?.error, m.error_generic()) };
				return undefined;
			}
			links[field] = r.data.url;
		}
		return links;
	}

	async function openLink(action: Action) {
		const needsLinks = shareLinkFields(action.url).length > 0;
		// A browser can refuse a new tab that opens after a wait. So the tab
		// opens first, and gets its address when the share links are there.
		const tab = needsLinks ? window.open('', '_blank') : null;
		const links = needsLinks ? await makeShareLinks(action.url) : {};
		if (!links) {
			tab?.close();
			return;
		}
		const url = fillActionUrl(action.url, recipe, scale, location.href, links);
		if (!isWebAddress(url)) {
			tab?.close();
			message = { tone: 'error', text: m.actions_bad_address() };
			return;
		}
		if (tab) {
			// The page of the action must not reach back into this page.
			tab.opener = null;
			tab.location.href = url;
		} else window.open(url, '_blank', 'noopener');
	}

	async function send(action: Action) {
		const r = await api
			.POST('/api/v1/recipe-actions/{id}/run', {
				params: { path: { id: action.id } },
				body: { recipeId: recipe.id, scale }
			})
			.catch(() => undefined);
		if (!r?.data) {
			message = { tone: 'error', text: problemMessage(r?.error, m.error_generic()) };
		} else if (r.data.ok) {
			message = { tone: 'success', text: m.actions_sent({ title: action.title }) };
		} else {
			message = {
				tone: 'error',
				text: m.actions_not_sent({
					title: action.title,
					problem: problemText(r.data.problem, r.data.status)
				})
			};
		}
	}

	async function run(action: Action) {
		if (busy) return;
		busy = action.id;
		message = null;
		await (action.kind === 'post' ? send(action) : openLink(action));
		busy = '';
	}
</script>

<section aria-labelledby={titleId} class="grid gap-4 rounded-xl border bg-card p-5">
	<div class="flex flex-wrap items-start gap-2">
		<h2 id={titleId} class="mr-auto text-lg font-semibold">{m.actions_title()}</h2>
		<Button variant="outline" size="sm" onclick={onclose}>{m.close()}</Button>
	</div>
	<p class="text-sm text-muted-foreground">{m.actions_intro()}</p>
	{#if message}<Alert tone={message.tone}>{message.text}</Alert>{/if}
	<ul class="grid gap-2">
		{#each actions as action (action.id)}
			<li class="flex flex-wrap items-center gap-x-3 gap-y-1">
				<Button variant="outline" disabled={busy !== ''} onclick={() => run(action)}>
					{action.title}
				</Button>
				<span class="text-xs text-muted-foreground">
					{action.kind === 'post' ? m.actions_kind_post_hint() : m.actions_kind_link_hint()}
				</span>
			</li>
		{/each}
	</ul>
	{#if canEdit}
		<p class="text-sm">
			<a
				href={resolve('/(app)/household/actions')}
				class="text-primary underline-offset-4 hover:underline"
			>
				{m.actions_manage()}
			</a>
		</p>
	{/if}
</section>
