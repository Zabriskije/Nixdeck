/** A file's change not applied yet: shown as a mark on its name. */
export type Pending = 'changed' | 'created' | 'deleted';

const words: Record<Pending, string> = { changed: 'Changed', created: 'New', deleted: 'Deleted' };

export const pendingText = (p: Pending) => `${words[p]}, not applied yet`;
