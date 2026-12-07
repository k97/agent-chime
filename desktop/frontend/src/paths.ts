/** The sound pack a path is in, if any. */
export const packOf = (path: string) => /[\\/]packs[\\/]([^\\/]+)[\\/]/.exec(path)?.[1];
/** The name of a sound bundled with the engine, as the sound list gives it; undefined for any other path. */
export const bundledName = (path: string) =>
    /^\$\{(?:CLAUDE_PLUGIN_ROOT|AGENT_NOTIFICATIONS_ROOT)\}[\\/]sounds[\\/](?:.*[\\/])?([^\\/]+?)(?:\.[^.\\/]+)?$/.exec(path)?.[1];
