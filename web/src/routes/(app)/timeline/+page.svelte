<script lang="ts">
	import { api } from '#lib/api/client.js';
	import type { components } from '#lib/api/schema.js';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { KIND_CHOICES, type KindChoice } from '#lib/social/marks.js';
	import Timeline from '#lib/social/Timeline.svelte';

	type Household = components['schemas']['HouseholdOut'];

	const kindLabels: Record<KindChoice, () => string> = {
		'': m.timeline_kind_all,
		made: m.timeline_kind_made,
		note: m.timeline_kind_note,
		created: m.timeline_kind_created
	};

	let kind = $state<string>('');
	let householdId = $state('');
	let households = $state<Household[]>([]);

	$effect(() => {
		void api.GET('/api/v1/groups/self/households').then((r) => (households = r.data ?? []));
	});
</script>

<svelte:head><title>{m.timeline_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.timeline_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.timeline_intro()}</p>
</div>

<div class="grid max-w-xl gap-3 sm:grid-cols-2">
	<Select label={m.timeline_kind()} bind:value={kind}>
		{#each KIND_CHOICES as choice (choice)}
			<option value={choice}>{kindLabels[choice]()}</option>
		{/each}
	</Select>
	{#if households.length > 1}
		<Select label={m.nav_household()} bind:value={householdId}>
			<option value="">{m.recipes_all_households()}</option>
			{#each households as h (h.id)}
				<option value={h.id}>{h.name}</option>
			{/each}
		</Select>
	{/if}
</div>

<div class="max-w-3xl">
	<Timeline kind={kind as KindChoice} {householdId} empty={m.timeline_empty_group()} />
</div>
