/** Text in einer Zeile. Zeichen, die Markdown als Auszeichnung liest, werden maskiert. */
export const plain = (text: string) => text.replace(/\s+/g, ' ').trim().replace(/[\\`*_[\]<>|]/g, '\\$&');

export const mdTable = (head: readonly string[], rows: readonly (readonly string[])[]) =>
	[head.map(plain), head.map(() => '---'), ...rows.map((r) => r.map(plain))].map((r) => `| ${r.join(' | ')} |`).join('\n');

/** Rückt Überschriften ein, damit ein eingefügter Text unter seinem Kapitel bleibt. Codeblöcke bleiben unberührt. */
export function demote(text: string, by: number): string {
	let fence = '';
	return text.split('\n').map((line) => {
		const mark = /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(line);
		if (mark) {
			if (!fence) fence = mark[1]!;
			else if (mark[1]![0] === fence[0] && mark[1]!.length >= fence.length && !mark[2]!.trim()) fence = '';
			return line;
		}
		return fence ? line : line.replace(/^( {0,3})(#{1,6})(?=\s|$)/, (_, pad: string, marks: string) => pad + '#'.repeat(Math.min(6, marks.length + by)));
	}).join('\n');
}
