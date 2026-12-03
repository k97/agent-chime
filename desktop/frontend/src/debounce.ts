// No imports, so checks/debounce.check.ts runs it under plain Node.
/** push() keeps only the latest job and runs it once calls have been quiet for ms; flush() runs it now. */
export function debounce(ms: number) {
    let timer: ReturnType<typeof setTimeout> | undefined, job: (() => void) | null = null;
    const flush = () => {
        clearTimeout(timer);
        const run = job;
        job = null; // first, so a job that flushes again does not run twice
        run?.();
    };
    return {
        push(next: () => void) {
            job = next;
            clearTimeout(timer);
            timer = setTimeout(flush, ms);
        },
        flush,
        cancel() {
            clearTimeout(timer);
            job = null;
        },
    };
}
