<script lang="ts">
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import type { components } from '#lib/api/schema.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { substitutionText } from '#lib/data/substitutions.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	type Check = components['schemas']['AICheckOut'];
	type Parsed = components['schemas']['ParsedIngredientOut'];

	const roles = ['text', 'image'] as const;

	let checks = $state<Record<string, Check | string>>({});
	let checking = $state('');

	let lines = $state('2 cups flour, sifted\n1 1/2 tbsp olive oil\n3 large eggs\nsalt to taste');
	let reader = $state('nlp');
	let parsed = $state<Parsed[]>([]);
	let parsing = $state(false);
	let parseError = $state('');

	/** Says in a sentence how a model answered. */
	function checkText(c: Check): string {
		if (c.ok) return m.admin_ai_ok({ model: c.model });
		if (c.problem === 'off') return m.admin_ai_off();
		if (c.problem === 'status') return m.admin_ai_status({ status: c.status });
		if (c.problem === 'rateLimited') return m.admin_ai_rate_limited();
		if (c.problem === 'unreachable') return m.admin_ai_unreachable();
		return m.admin_ai_bad_answer();
	}

	async function check(role: (typeof roles)[number]) {
		if (checking) return;
		checking = role;
		const r = await api.POST('/api/v1/admin/ai/check', { body: { role } }).catch(() => undefined);
		checking = '';
		checks[role] = r?.data ?? problemMessage(r?.error, m.error_generic());
	}

	async function parse(e: SubmitEvent) {
		e.preventDefault();
		const list = lines
			.split('\n')
			.map((l) => l.trim())
			.filter((l) => l !== '');
		if (parsing || list.length === 0) return;
		parsing = true;
		parseError = '';
		const r = await api
			.POST('/api/v1/ingredients/parse', {
				body: { lines: list, reader: reader as 'nlp' | 'rules' | 'ai' }
			})
			.catch(() => undefined);
		parsing = false;
		if (r?.data) parsed = r.data.items;
		else {
			parsed = [];
			parseError = problemMessage(r?.error, m.error_generic());
		}
	}

	const quantity = (q?: number) =>
		q === undefined ? '' : q.toLocaleString(getLocale(), { maximumFractionDigits: 3 });

	/** How sure the reader is of each part that the line has. */
	function confidenceParts(p: Parsed): string {
		const c = p.confidence;
		if (!c) return '';
		return [
			p.quantity !== undefined && m.admin_parser_conf_quantity({ value: percent(c.quantity) }),
			p.unitText !== '' && m.admin_parser_conf_unit({ value: percent(c.unit) }),
			p.foodText !== '' && m.admin_parser_conf_food({ value: percent(c.food) }),
			p.note !== '' && m.admin_parser_conf_note({ value: percent(c.note) })
		]
			.filter(Boolean)
			.join(', ');
	}

	/** A confidence from 0 to 1 as a percentage. */
	const percent = (c: number) =>
		c.toLocaleString(getLocale(), { style: 'percent', maximumFractionDigits: 0 });
</script>

<svelte:head><title>{m.admin_checks_page_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.admin_checks_page_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.admin_checks_page_intro()}</p>
</div>

<Card title={m.admin_ai_title()} description={m.admin_ai_intro()}>
	<ul class="grid gap-3">
		{#each roles as role (role)}
			{@const result = checks[role]}
			<li class="grid gap-2">
				<div class="flex flex-wrap items-center gap-3">
					<Button variant="outline" disabled={checking !== ''} onclick={() => check(role)}>
						{role === 'text' ? m.admin_ai_check_text() : m.admin_ai_check_image()}
					</Button>
					{#if checking === role}<span class="text-sm text-muted-foreground" role="status">
							{m.admin_ai_checking()}
						</span>{/if}
				</div>
				{#if typeof result === 'string'}
					<Alert tone="error">{result}</Alert>
				{:else if result}
					<Alert tone={result.ok ? 'success' : 'error'}>{checkText(result)}</Alert>
				{/if}
			</li>
		{/each}
	</ul>
</Card>

<Card title={m.admin_parser_title()} description={m.admin_parser_intro()} class="min-w-0">
	<form class="grid gap-3" onsubmit={parse}>
		<Textarea label={m.admin_parser_lines()} bind:value={lines} rows={5} />
		<Select label={m.admin_parser_reader()} bind:value={reader} class="max-w-60">
			<option value="nlp">{m.admin_parser_nlp()}</option>
			<option value="rules">{m.admin_parser_rules()}</option>
			<option value="ai">{m.admin_parser_ai()}</option>
		</Select>
		<div><Button type="submit" disabled={parsing}>{m.admin_parser_read()}</Button></div>
	</form>
	{#if parseError}<div class="mt-3"><Alert tone="error">{parseError}</Alert></div>{/if}
	{#if parsed.length}
		<div class="mt-4 overflow-x-auto">
			<table class="w-full text-left text-sm">
				<thead class="text-muted-foreground">
					<tr>
						<th class="py-1 pr-3 font-medium">{m.admin_parser_line()}</th>
						<th class="py-1 pr-3 font-medium">{m.admin_parser_quantity()}</th>
						<th class="py-1 pr-3 font-medium">{m.admin_parser_unit()}</th>
						<th class="py-1 pr-3 font-medium">{m.admin_parser_food()}</th>
						<th class="py-1 pr-3 font-medium">{m.admin_parser_note()}</th>
						<th class="py-1 pr-3 font-medium">{m.admin_parser_alternatives()}</th>
						<th class="py-1 font-medium">{m.admin_parser_confidence()}</th>
					</tr>
				</thead>
				<tbody>
					{#each parsed as p, i (i)}
						{@const c = p.confidence}
						<tr class="border-t align-top">
							<td class="py-1 pr-3">{p.input}</td>
							<td class="py-1 pr-3">{quantity(p.quantity)}</td>
							<td class="py-1 pr-3">{p.unit?.name ?? p.unitName}</td>
							<td class="py-1 pr-3">{p.food?.name ?? p.foodText}</td>
							<td class="py-1 pr-3">{p.note}</td>
							<td class="py-1 pr-3">{p.substitutions.map(substitutionText).join('; ')}</td>
							<td class="py-1">
								{#if c}
									<span class="font-medium">{percent(c.average)}</span>
									<span class="block text-xs text-muted-foreground">{confidenceParts(p)}</span>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</Card>
