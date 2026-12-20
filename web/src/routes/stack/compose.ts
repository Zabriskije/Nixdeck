/** Whether a text is a Docker Compose file rather than Nix: it has `services:` at its top level. */
export const isCompose = (text: string | undefined) => !!text && /^services[ \t]*:/m.test(text);
