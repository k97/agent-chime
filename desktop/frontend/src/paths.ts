/** The sound pack a path is in, if any. */
export const packOf = (path: string) => /[\\/]packs[\\/]([^\\/]+)[\\/]/.exec(path)?.[1];
