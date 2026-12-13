<script lang="ts">
	import type { Snippet } from 'svelte';

	/** The table's rows and header; class reaches the <table>, for its own column widths. */
	let { children, class: className = '' }: { children: Snippet; class?: string } = $props();
</script>

<div class="frame">
	<table class={className}>
		{@render children()}
	</table>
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
		}

		tbody tr {
			border-bottom: 1px solid color-mix(in srgb, var(--color-border) 60%, transparent);

			&:last-child {
				border-bottom: 0;
			}
			&:hover {
				background: color-mix(in srgb, var(--color-muted-bg) 20%, transparent);
			}
		}

		td {
			vertical-align: middle;
		}
	}
</style>
