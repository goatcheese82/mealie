<script lang="ts">
	import OrganizerList from '#lib/data/OrganizerList.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<OrganizerList kind="tools" title={m.data_tools()} addLabel={m.data_add_tool()} user={data.user} />
