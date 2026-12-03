// Makes outside text safe inside HTML, in text and in double-quoted attributes.
export const esc = (s: string) => s.replace(/[&<>"]/g, c => ({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;"})[c]!);
