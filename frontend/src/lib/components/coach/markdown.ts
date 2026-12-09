// Tiny safe markdown subset for coach messages. Produces a token tree rendered by Markdown.svelte
// with plain Svelte text nodes, so model output can never inject HTML.

export type Inline =
	| { t: 'text'; v: string }
	| { t: 'b'; c: Inline[] }
	| { t: 'i'; c: Inline[] }
	| { t: 'code'; v: string }
	| { t: 'a'; href: string; external: boolean; c: Inline[] };

export type MdBlock =
	| { t: 'p'; c: Inline[][] }
	| { t: 'h'; level: number; c: Inline[] }
	| { t: 'ul'; items: Inline[][] }
	| { t: 'ol'; start: number; items: Inline[][] }
	| { t: 'pre'; v: string };

const INLINE =
	/(\*\*([^*]+?)\*\*)|(__([^_]+?)__)|(`([^`]+)`)|(\[([^\]]+)\]\(([^)\s]+)\))|(\*([^*\s][^*]*?)\*)|(\b_([^_\s][^_]*?)_\b)/;

/** Only http(s) links and in-app absolute paths are allowed. */
export function safeHref(href: string): { href: string; external: boolean } | null {
	if (/^https?:\/\//i.test(href)) return { href, external: true };
	if (/^\/(?!\/)[\w\-/?=&#.%]*$/.test(href)) return { href, external: false };
	return null;
}

export function parseInline(src: string): Inline[] {
	const out: Inline[] = [];
	let rest = src;
	while (rest) {
		const m = INLINE.exec(rest);
		if (!m) {
			out.push({ t: 'text', v: rest });
			break;
		}
		if (m.index > 0) out.push({ t: 'text', v: rest.slice(0, m.index) });
		if (m[1]) out.push({ t: 'b', c: parseInline(m[2]) });
		else if (m[3]) out.push({ t: 'b', c: parseInline(m[4]) });
		else if (m[5]) out.push({ t: 'code', v: m[6] });
		else if (m[7]) {
			const safe = safeHref(m[9]);
			if (safe) out.push({ t: 'a', ...safe, c: parseInline(m[8]) });
			else out.push({ t: 'text', v: m[8] });
		} else if (m[10]) out.push({ t: 'i', c: parseInline(m[11]) });
		else if (m[12]) out.push({ t: 'i', c: parseInline(m[13]) });
		rest = rest.slice(m.index + m[0].length);
	}
	return out;
}

export function parseMarkdown(src: string): MdBlock[] {
	const lines = src.replace(/\r\n?/g, '\n').split('\n');
	const blocks: MdBlock[] = [];
	let para: string[] = [];
	let list: { t: 'ul' | 'ol'; start: number; items: string[] } | null = null;

	const flushPara = () => {
		if (para.length) blocks.push({ t: 'p', c: para.map(parseInline) });
		para = [];
	};
	const flushList = () => {
		if (!list) return;
		const items = list.items.map(parseInline);
		blocks.push(list.t === 'ul' ? { t: 'ul', items } : { t: 'ol', start: list.start, items });
		list = null;
	};

	for (let i = 0; i < lines.length; i++) {
		const line = lines[i];
		if (/^\s*```/.test(line)) {
			flushPara();
			flushList();
			const code: string[] = [];
			i++;
			while (i < lines.length && !/^\s*```/.test(lines[i])) code.push(lines[i++]);
			blocks.push({ t: 'pre', v: code.join('\n') });
			continue;
		}
		const h = /^(#{1,6})\s+(.*)$/.exec(line);
		if (h) {
			flushPara();
			flushList();
			blocks.push({ t: 'h', level: h[1].length, c: parseInline(h[2]) });
			continue;
		}
		const ul = /^\s*[-*•]\s+(.*)$/.exec(line);
		const ol = /^\s*(\d+)[.)]\s+(.*)$/.exec(line);
		if (ul || ol) {
			flushPara();
			const kind = ul ? 'ul' : 'ol';
			if (!list || list.t !== kind) {
				flushList();
				list = { t: kind, start: ol ? Number(ol[1]) : 1, items: [] };
			}
			list.items.push(ul ? ul[1] : ol![2]);
			continue;
		}
		if (!line.trim()) {
			flushPara();
			flushList();
			continue;
		}
		if (list && /^\s{2,}\S/.test(line)) {
			list.items[list.items.length - 1] += ` ${line.trim()}`;
			continue;
		}
		flushList();
		para.push(line);
	}
	flushPara();
	flushList();
	return blocks;
}
