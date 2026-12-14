<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import CopyField from '#lib/components/ui/copy-field.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { ENTRY_TYPES } from '#lib/planner/entries.js';
	import {
		DEFAULT_DESCRIPTION,
		DEFAULT_SUMMARY,
		defaultChoices,
		feedAddress,
		feedProblem,
		FEED_FIELDS
	} from '#lib/planner/feed.js';
	import { typeLabel } from '#lib/planner/labels.js';
	import type { PageProps } from './$types';

	type Feed = components['schemas']['MealPlanFeedOut'];

	let { data }: PageProps = $props();
	const canManage = $derived(data.user.permissions.admin || data.user.permissions.manageHousehold);

	let feed = $state<Feed | undefined>();
	let error = $state('');
	let busy = $state(false);
	// The step that asks before it runs: "new" or "off".
	let confirming = $state('');

	// The options are only in the address. Mealie does not keep them.
	const choices = $state(defaultChoices(Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'));
	const problem = $derived(feedProblem(choices));
	const problemText = $derived(
		problem &&
			{
				'no-meal': m.planner_feed_error_meal,
				time: m.planner_feed_error_time,
				zone: m.planner_feed_error_zone,
				length: m.planner_feed_error_length,
				text: m.planner_feed_error_text
			}[problem]()
	);
	const address = $derived(feed?.url && !problem ? feedAddress(feed.url, choices) : '');
	const hasTime = $derived(ENTRY_TYPES.some((t) => choices.types[t] && choices.times[t]));

	async function load() {
		const result = await api.GET('/api/v1/meal-plan/feed').catch(() => undefined);
		if (result?.data) feed = result.data;
		else error = problemMessage(result?.error, m.planner_feed_load_failed());
	}
	void load();

	async function turnOn() {
		if (busy) return;
		busy = true;
		error = '';
		const result = await api.PUT('/api/v1/meal-plan/feed').catch(() => undefined);
		if (result?.data) feed = result.data;
		else error = problemMessage(result?.error, m.error_generic());
		confirming = '';
		busy = false;
	}

	async function turnOff() {
		if (busy) return;
		busy = true;
		error = '';
		const result = await api.DELETE('/api/v1/meal-plan/feed').catch(() => undefined);
		if (result?.response.ok) feed = { enabled: false };
		else error = problemMessage(result?.error, m.error_generic());
		confirming = '';
		busy = false;
	}
</script>

<svelte:head><title>{m.planner_feed_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.planner_feed_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.planner_feed_intro()}</p>
</div>

<div>
	<a href={resolve('/(app)/planner')} class={buttonVariants({ variant: 'outline' })}>
		{m.planner_rules_back()}
	</a>
</div>

{#if error}<Alert tone="error">{error}</Alert>{/if}

{#if !feed}
	{#if !error}
		<p class="text-sm text-muted-foreground" role="status">{m.planner_feed_loading()}</p>
	{/if}
{:else if !feed.enabled}
	<Card title={m.planner_feed_off_title()}>
		<p class="text-sm text-muted-foreground">{m.planner_feed_secret()}</p>
		{#if canManage}
			<Button class="mt-4" disabled={busy} onclick={turnOn}>{m.planner_feed_turn_on()}</Button>
		{:else}
			<p class="mt-3 text-sm">{m.planner_feed_ask_manager()}</p>
		{/if}
	</Card>
{:else}
	<Card title={m.planner_feed_address_title()}>
		<div class="grid gap-3">
			{#if address}
				<CopyField label={m.planner_feed_address()} value={address} />
			{:else if problemText}
				<Alert tone="error">{problemText}</Alert>
			{/if}
			<p class="text-sm text-muted-foreground">{m.planner_feed_how()}</p>
			<p class="text-sm text-muted-foreground">{m.planner_feed_secret()}</p>
		</div>
	</Card>

	<Card title={m.planner_feed_options_title()} description={m.planner_feed_options_hint()}>
		<div class="grid gap-5">
			<fieldset class="grid gap-2">
				<legend class="mb-2 text-sm font-medium">{m.planner_feed_meals()}</legend>
				{#each ENTRY_TYPES as t (t)}
					<div class="flex flex-wrap items-center gap-x-4 gap-y-1">
						<div class="w-32">
							<Checkbox label={typeLabel[t]()} bind:checked={choices.types[t]} />
						</div>
						<input
							type="time"
							aria-label={m.planner_feed_time_of({ meal: typeLabel[t]() })}
							bind:value={choices.times[t]}
							disabled={!choices.types[t]}
							class="h-9 rounded-md border border-input bg-transparent px-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
						/>
						{#if choices.types[t] && choices.times[t]}
							<Button variant="ghost" size="sm" onclick={() => (choices.times[t] = '')}>
								{m.planner_feed_whole_day()}
							</Button>
						{/if}
					</div>
				{/each}
				<p class="text-xs text-muted-foreground">{m.planner_feed_times_hint()}</p>
			</fieldset>

			{#if hasTime}
				<div class="grid gap-4 sm:grid-cols-2">
					<Field
						label={m.planner_feed_zone()}
						hint={m.planner_feed_zone_hint()}
						bind:value={choices.zone}
						class="self-start"
						maxlength={64}
						spellcheck="false"
					/>
					<Field
						label={m.planner_feed_length()}
						bind:value={choices.length}
						class="self-start"
						inputmode="numeric"
						maxlength={4}
					/>
				</div>
			{/if}

			<Checkbox label={m.planner_feed_recipes_only()} bind:checked={choices.recipesOnly} />

			<details>
				<summary class="cursor-pointer text-sm font-medium">{m.planner_feed_text_title()}</summary>
				<div class="mt-3 grid gap-4">
					<Field
						label={m.planner_feed_summary()}
						bind:value={choices.summary}
						placeholder={DEFAULT_SUMMARY}
						maxlength={500}
						spellcheck="false"
					/>
					<Textarea
						label={m.planner_feed_description()}
						bind:value={choices.description}
						placeholder={DEFAULT_DESCRIPTION}
						rows={4}
						maxlength={500}
						spellcheck="false"
					/>
					<p class="text-xs text-muted-foreground">
						{m.planner_feed_fields_hint()}
						<span class="font-mono">{FEED_FIELDS.map((f) => '${' + f + '}').join(' ')}</span>
					</p>
				</div>
			</details>
		</div>
	</Card>

	{#if canManage}
		<Card title={m.planner_feed_manage_title()}>
			{#if confirming === 'new'}
				<p class="text-sm">{m.planner_feed_new_confirm()}</p>
				<div class="mt-3 flex flex-wrap gap-2">
					<Button variant="destructive" disabled={busy} onclick={turnOn}>
						{m.planner_feed_new()}
					</Button>
					<Button variant="outline" onclick={() => (confirming = '')}>{m.cancel()}</Button>
				</div>
			{:else if confirming === 'off'}
				<p class="text-sm">{m.planner_feed_off_confirm()}</p>
				<div class="mt-3 flex flex-wrap gap-2">
					<Button variant="destructive" disabled={busy} onclick={turnOff}>
						{m.planner_feed_turn_off()}
					</Button>
					<Button variant="outline" onclick={() => (confirming = '')}>{m.cancel()}</Button>
				</div>
			{:else}
				<div class="flex flex-wrap gap-2">
					<Button variant="outline" onclick={() => (confirming = 'new')}>
						{m.planner_feed_new()}
					</Button>
					<Button variant="outline" onclick={() => (confirming = 'off')}>
						{m.planner_feed_turn_off()}
					</Button>
				</div>
			{/if}
		</Card>
	{/if}
{/if}
