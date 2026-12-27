<script lang="ts">
	import Menu from '#lib/components/Menu.svelte';
	import MenuItem from '#lib/components/MenuItem.svelte';
	import SettingList from '#lib/components/SettingList.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import { AddIcon, ContainerIcon, ContainerMultiIcon } from '#lib/icons.ts';
	import { files } from '#lib/files.svelte.ts';
	import { linkedName } from '#lib/links.ts';
	import { live } from '#lib/live.svelte.ts';
	import { settings } from '#lib/settings.svelte.ts';
	import { shown } from '#lib/shown.svelte.ts';
	import { SvelteSet } from 'svelte/reactivity';
	import Section from '../Section.svelte';
	import Setting from '../Setting.svelte';
	import LinkList from './LinkList.svelte';
	import LinkRow from './LinkRow.svelte';

	type Key = 'newTab' | 'showPorts';
	const toggles: [Key, string][] = [
		['newTab', 'Open links in a new tab'],
		['showPorts', 'Show ports']
	];

	let error = $state<string | null>(null);
	// Which setting the error is about.
	let failed = $state<Key>();
	async function save(key: Key, on: boolean) {
		failed = key;
		error = await shown.change({ [key]: on });
	}

	files.load();

	/** The containers and groups with a row and no link kept yet. */
	const added = new SvelteSet<string>();
	const names = $derived(
		[...files.groups.map((f) => `${f.group}.target`), ...live.units.keys()]
			.map((unit) => ({ unit, name: linkedName(unit), group: unit.endsWith('.target') }))
			.sort((a, b) => a.name.localeCompare(b.name))
	);
	const listed = (unit: string) => unit in shown.state.links || added.has(unit);
	const rows = $derived(names.filter((n) => listed(n.unit)));
	const others = $derived(names.filter((n) => !listed(n.unit)));
</script>

{#if !live.ready || !files.ready}
	<Spinner placeholder />
{:else}
	<Section title="Custom links">
		{#snippet actions()}
			<Menu framed label="Add link" disabled={settings.locked || !others.length}>
				{#snippet trigger()}<AddIcon />{/snippet}
				{#each others as { unit, name, group } (unit)}
					<MenuItem
						icon={group ? ContainerMultiIcon : ContainerIcon}
						onclick={() => added.add(unit)}
					>
						<span>
							{name}{#if group}<span class="sr-only"> (group)</span>{/if}
						</span>
					</MenuItem>
				{/each}
			</Menu>
		{/snippet}
		{#snippet description()}<p>Links to show next to your containers’ names.</p>{/snippet}

		{#if rows.length}
			<LinkList>
				{#each rows as { unit, name, group } (unit)}
					<LinkRow
						{unit}
						{name}
						{group}
						fresh={added.has(unit)}
						onclear={() => added.add(unit)}
						onremove={() => added.delete(unit)}
					/>
				{/each}
			</LinkList>
		{:else}
			<p class="description">
				{settings.managed ? 'No links.' : 'No links yet: add one to a container or a group.'}
			</p>
		{/if}
	</Section>

	<hr />

	<Section title="Options">
		<SettingList>
			{#each toggles as [key, label] (key)}
				<Setting {label} control="before" error={failed === key ? error : null}>
					{#snippet children(id)}
						<Switch
							{id}
							checked={shown.state[key]}
							disabled={settings.locked}
							onchange={(e) => save(key, e.currentTarget.checked)}
						/>
					{/snippet}
				</Setting>
			{/each}
		</SettingList>
	</Section>
{/if}
