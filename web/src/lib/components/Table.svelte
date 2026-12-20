<script lang="ts">
	import type { Snippet } from 'svelte';

	/**
	 * The table's rows and header; class reaches the <table>, for its own column widths. empty, when
	 * given, shows below the header in place of rows: outside the table, so its columns stay as they
	 * are with none.
	 */
	let {
		children,
		empty,
		class: className = ''
	}: { children: Snippet; empty?: Snippet; class?: string } = $props();
</script>

<div class="frame">
	<table class={className}>
		{@render children()}
	</table>
	{#if empty}<div class="empty">{@render empty()}</div>{/if}
</div>

<style>
	.frame {
		position: relative;
		max-width: 100%;
		overflow: auto;
		border: 1px solid var(--color-border);
		border-radius: var(--radius-md);
	}

	.empty {
		display: grid;
		place-items: center;
		height: 9.25rem;
		padding-inline: var(--card-padding);
		font-size: 0.875rem;
		text-align: center;
	}

	table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.875rem;
	}

	table :global {
		thead {
			border-bottom: 2px solid color-mix(in srgb, var(--color-border) 50%, transparent);
			background: var(--color-table-header);
		}

		th {
			height: 3rem;
			color: var(--color-muted);
			font-weight: 500;
			text-align: start;
			white-space: nowrap;
		}

		tbody tr {
			border-bottom: 1px solid var(--color-divider);

			&:last-child {
				border-bottom: 0;
			}
			@media (hover: hover) {
				&:hover {
					background: color-mix(in srgb, var(--color-muted-bg) 20%, transparent);
				}
			}
		}

		td {
			vertical-align: middle;
		}
	}
</style>
