<script lang="ts">
	import type { Snippet } from 'svelte';

	/**
	 * The table's rows and header; class reaches the <table>, for its own column widths. empty, when
	 * given, shows below the header in place of rows: outside the table, so its columns stay as they
	 * are with none. A cell with class actions holds the row's buttons, at its end.
	 *
	 * Its knobs, as custom properties on the table's class: --cell-start and --cell-end, a cell's
	 * room on either side; --cell-edge, the first cell's at the table's edge; --row-height.
	 */
	let {
		children,
		empty,
		sortable = false,
		class: className = ''
	}: {
		children: Snippet;
		empty?: Snippet;
		/** Each header is a ghost button that sorts by its column, its text over the cells'. */
		sortable?: boolean;
		class?: string;
	} = $props();
</script>

<div class="frame" class:sortable>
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
		line-height: var(--leading-sm);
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

	/* A row as tall as a small button with room around it. */
	.frame :global(:where(table)) {
		--cell-start: var(--space-4);
		--cell-end: var(--space-4);
		--cell-edge: var(--space-5);
		--row-height: calc(var(--control-height-sm) + 2 * var(--space-2));
	}

	.frame :global(:where(th, td)) {
		padding: 0 var(--cell-end) 0 var(--cell-start);

		&:first-child {
			padding-inline-start: var(--cell-edge);
		}
	}

	.frame :global(:where(td)) {
		height: var(--row-height);
		white-space: nowrap;
	}

	.frame :global(:where(td.actions)) {
		width: 1%;
		padding-inline-end: var(--space-3);
		text-align: end;

		& > :global(*) {
			vertical-align: middle;
		}
	}

	/* A row's name, with what follows it (its marks, a pill). */
	.frame :global(:where(.name)) {
		display: flex;
		align-items: center;
		gap: var(--mark-gap);
		font-weight: 500;
	}

	/* An icon in place of a row's button, as wide as one, saying why there is none. */
	.frame :global(:where(.action-icon)) {
		display: inline-flex;
		justify-content: center;
		align-items: center;
		width: var(--control-height-sm);
		color: var(--color-muted);
		font-size: var(--icon-size);
	}

	/* A header's text where its cells' starts, past its button's own padding. */
	.sortable :global(:where(th)) {
		/* A small button's padding. */
		--sort-inset: var(--space-3);

		padding-inline-start: calc(var(--cell-start) - var(--sort-inset));

		&:first-child {
			padding-inline-start: calc(var(--cell-edge) - var(--sort-inset));
		}
	}

	/* As quick as the rows' hover; held down while its column sorts. */
	.sortable :global(th .button) {
		transition-duration: var(--duration-fast);
	}

	.sortable :global(th[aria-sort] .button) {
		background: var(--color-hover);
		color: var(--color-text);
	}
</style>
