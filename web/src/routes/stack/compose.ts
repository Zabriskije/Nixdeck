/**
 * Whether a text is one the server converts to Nix: a Docker Compose file (`services:` at its
 * top level) or `docker run` commands, as pasted from a guide.
 */
export const convertible = (text: string | undefined) =>
	!!text &&
	(/^services[ \t]*:/m.test(text) ||
		/^[ \t]*(?:\$[ \t]+)?(?:sudo[ \t]+)?(?:docker|podman)[ \t]+(?:container[ \t]+)?(?:run|create)\b/m.test(
			text
		));
