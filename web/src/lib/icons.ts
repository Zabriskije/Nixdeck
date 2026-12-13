// Every glyph the app uses, by role. Components import from here, never from '~icons/*' directly,
// so swapping an icon is a one-line change here and the role name at the call site never moves.

import type { Component } from 'svelte';
import type { SvelteHTMLElements } from 'svelte/elements';
export type IconComponent = Component<SvelteHTMLElements['svg']>;

export { default as AccountIcon } from '~icons/lucide/user-round';
export { default as AddIcon } from '~icons/lucide/plus';
export { default as AlertsIcon } from '~icons/lucide/bell';
export { default as ClearIcon } from '~icons/lucide/x';
export { default as ContainerIcon } from '~icons/lucide/container';
export { default as CopyIcon } from '~icons/lucide/copy';
export { default as CpuIcon } from '~icons/lucide/cpu';
export { default as DarkThemeIcon } from '~icons/lucide/moon-star';
export { default as DeleteIcon } from '~icons/lucide/trash-2';
export { default as DiskIcon } from '~icons/lucide/hard-drive';
export { default as DiskIoIcon } from '~icons/lucide/hard-drive-download';
export { default as EditIcon } from '~icons/lucide/pen-box';
export { default as FileIcon } from '~icons/lucide/file-box';
export { default as GenerationIcon } from '~icons/lucide/layers';
export { default as GpuIcon } from '~icons/lucide/gpu';
export { default as HostnameIcon } from '~icons/lucide/monitor';
export { default as KeyIcon } from '~icons/lucide/key-round';
export { default as LatestIcon } from '~icons/lucide/arrow-down-to-line';
export { default as LightThemeIcon } from '~icons/lucide/sun';
export { default as LoadIcon } from '~icons/lucide/gauge';
export { default as LoadingIcon } from '~icons/lucide/loader-circle';
export { default as LockIcon } from '~icons/lucide/lock';
export { default as LogsIcon } from '~icons/lucide/scroll-text';
export { default as MemoryIcon } from '~icons/lucide/memory-stick';
export { default as MenuIcon } from '~icons/lucide/ellipsis';
export { default as NetIcon } from '~icons/lucide/ethernet-port';
export { default as NixosIcon } from '~icons/simple-icons/nixos';
export { default as RebuiltIcon } from '~icons/lucide/hammer';
export { default as RestartIcon } from '~icons/lucide/rotate-cw';
export { default as SearchIcon } from '~icons/lucide/search';
export { default as SelectedIcon } from '~icons/lucide/check';
export { default as SelectIcon } from '~icons/lucide/chevron-down';
export { default as SettingsIcon } from '~icons/lucide/settings';
export { default as SignInIcon } from '~icons/lucide/log-in';
export { default as SignOutIcon } from '~icons/lucide/log-out';
export { default as SortIcon } from '~icons/lucide/arrow-up-down';
export { default as StartIcon } from '~icons/lucide/play';
export { default as StopIcon } from '~icons/lucide/square';
export { default as SystemThemeIcon } from '~icons/lucide/sun-moon';
export { default as TempIcon } from '~icons/lucide/thermometer';
export { default as UnmanagedIcon } from '~icons/lucide/route-off';
export { default as UptimeIcon } from '~icons/lucide/clock-arrow-up';
