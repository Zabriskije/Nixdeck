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
	{#if empty}<div class="empty-state">{@render empty()}</div>{/if}
</div>

<style>
	.frame {
		position: relative;
		max-width: 100%;
		overflow: auto;
		border: 1px solid var(--color-border);
		border-radius: var(--radius-md);
	}

	table {
		width: 100%;
		border-collapse: collapse;
		font-size: var(--text-sm);
	}

	table :global {
		thead {
			border-bottom: 2px solid color-mix(in srgb, var(--color-border) 50%, transparent);
			background: var(--color-table-header);
		}

		th {
			height: var(--space-12);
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

	/* The cells' room, a table of its own may change it: as tall as a small button with room
	   around it. */
	.frame :global(:where(th, td)) {
		padding: 0 var(--space-4);

		&:first-child {
			padding-inline-start: var(--space-5);
		}
	}

	.frame :global(:where(td)) {
		height: calc(var(--control-height-sm) + 2 * var(--space-2));
	}
</style>
