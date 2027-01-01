import type { NodeViewRendererProps } from '@tiptap/core';
import ImageNode from '@tiptap/extension-image';
import type { Node as PMNode } from '@tiptap/pm/model';
import { Plugin } from '@tiptap/pm/state';
import { Decoration, DecorationSet } from '@tiptap/pm/view';
import { api } from '#lib/api/client.ts';
import { renderDiagram, type Diagram } from '#lib/diagram.ts';
import { highlight, languages } from '#lib/highlight.ts';
import { m } from '#lib/paraglide/messages.js';
import { theme } from '#lib/theme.svelte.ts';
import { workspace } from '#lib/workspace.svelte.ts';
import { Code, RawBlock, Snippet, WikiLink } from './schema.ts';

type Range = { from: number; to: number; class: string };

/** Übersetzt die Ausgabe von highlight.js in Positionen, damit der Editor sie als Dekoration zeigen kann. */
function ranges(code: string, language: string): Range[] {
	const html = highlight(code, language);
	if (html === null) return [];
	const out: Range[] = [];
	let at = 0;
	const visit = (node: globalThis.Node, classes: string) => {
		if (node.nodeType === globalThis.Node.TEXT_NODE) {
			const length = node.nodeValue?.length ?? 0;
			if (classes) out.push({ from: at, to: at + length, class: classes });
			at += length;
			return;
		}
		const own = node instanceof HTMLElement ? `${classes} ${node.className}`.trim() : classes;
		node.childNodes.forEach((child) => visit(child, own));
	};
	visit(new DOMParser().parseFromString(html, 'text/html').body, '');
	return out;
}

function highlighting() {
	// Knoten sind unveränderlich, unveränderte Codeblöcke müssen also nicht neu gefärbt werden.
	const cache = new WeakMap<PMNode, Range[]>();
	const build = (doc: PMNode) => {
		const list: Decoration[] = [];
		doc.descendants((node, pos) => {
			if (node.type.name !== 'codeBlock') return true;
			let found = cache.get(node);
			if (!found) cache.set(node, (found = ranges(node.textContent, String(node.attrs.language ?? ''))));
			for (const r of found) list.push(Decoration.inline(pos + 1 + r.from, pos + 1 + r.to, { class: r.class }));
			return false;
		});
		return DecorationSet.create(doc, list);
	};
	const plugin: Plugin<DecorationSet> = new Plugin({
		state: { init: (_, state) => build(state.doc), apply: (tr, old) => (tr.docChanged ? build(tr.doc) : old) },
		props: { decorations: (state) => plugin.getState(state) }
	});
	return plugin;
}

const element = <K extends keyof HTMLElementTagNameMap>(tag: K, className = '') => {
	const el = document.createElement(tag);
	el.className = className;
	return el;
};

function setAttrs({ editor, getPos }: NodeViewRendererProps, attrs: Record<string, unknown>) {
	const pos = getPos();
	if (pos === undefined) return;
	const node = editor.state.doc.nodeAt(pos);
	if (node) editor.view.dispatch(editor.state.tr.setNodeMarkup(pos, undefined, { ...node.attrs, ...attrs }));
}

const CodeView = Code.extend({
	addProseMirrorPlugins() {
		return [...(this.parent?.() ?? []), highlighting()];
	},
	addNodeView() {
		return (props) => {
			let node = props.node;
			const dom = element('div', 'code-block');
			const language = element('input', 'mono language');
			const list = element('datalist');
			list.id = `languages-${Math.random().toString(36).slice(2)}`;
			for (const l of languages) list.append(new Option(l));
			language.setAttribute('list', list.id);
			language.setAttribute('aria-label', m.code_language());
			language.placeholder = m.code_language();
			language.value = String(node.attrs.language ?? '');
			language.disabled = !props.editor.isEditable;
			language.addEventListener('change', () => setAttrs(props, { language: language.value.trim().replace(/\s+/g, '-') }));
			language.addEventListener('keydown', (e) => {
				if (e.key !== 'Enter') return;
				e.preventDefault();
				language.blur();
				props.editor.commands.focus((props.getPos() ?? 0) + 1);
			});
			const pre = element('pre');
			const code = element('code');
			const preview = element('div', 'diagram');
			preview.contentEditable = 'false';
			pre.append(code);
			dom.append(language, list, pre, preview);

			let timer: ReturnType<typeof setTimeout> | undefined;
			let shown = '';
			const draw = (wait: number) => {
				clearTimeout(timer);
				const source = node.attrs.language === 'mermaid' ? node.textContent : '';
				if (source === shown) return;
				shown = source;
				if (!source.trim()) return preview.replaceChildren();
				timer = setTimeout(async () => {
					try {
						const image = await renderDiagram(source, !theme.light);
						if (source === shown) preview.replaceChildren(diagramImage(image));
					} catch {
						if (source === shown) preview.textContent = m.diagram_error();
					}
				}, wait);
			};
			draw(0);
			return {
				dom,
				contentDOM: code,
				stopEvent: (event) => event.target === language,
				ignoreMutation: (mutation) => !code.contains(mutation.target),
				update(next) {
					if (next.type !== node.type) return false;
					node = next;
					if (document.activeElement !== language) language.value = String(node.attrs.language ?? '');
					draw(600);
					return true;
				},
				destroy: () => clearTimeout(timer)
			};
		};
	}
});

export function diagramImage({ src, width, height }: Diagram): HTMLImageElement {
	const img = new Image(Math.ceil(width), Math.ceil(height));
	img.alt = m.diagram();
	img.src = src;
	return img;
}

const RawView = RawBlock.extend({
	addNodeView() {
		return (props) => {
			const dom = element('div', 'raw-block');
			const label = element('label', 'label');
			const area = element('textarea', 'mono');
			label.append(m.raw_block(), area);
			dom.append(label);
			area.value = String(props.node.attrs.text);
			area.disabled = !props.editor.isEditable;
			const fit = () => (area.rows = Math.min(30, area.value.split('\n').length + 1));
			fit();
			area.addEventListener('input', () => {
				fit();
				setAttrs(props, { text: area.value });
			});
			return {
				dom,
				stopEvent: (event) => event.target === area,
				ignoreMutation: () => true,
				update(next) {
					if (next.type !== props.node.type) return false;
					if (area.value !== next.attrs.text) area.value = String(next.attrs.text);
					return true;
				}
			};
		};
	}
});

const SnippetView = Snippet.extend({
	addNodeView() {
		return ({ node }) => {
			const item = workspace.library.find((i) => i.id === node.attrs.ref);
			const dom = element('div', 'snippet-block');
			const label = element('p', 'label');
			label.textContent = item ? m.cmd_snippet({ name: item.name }) : m.snippet_missing();
			const body = element('div');
			dom.append(label, body);
			if (item) {
				api.preview(item.body).then(
					(html) => (body.innerHTML = html), // vom Server bereinigt
					() => (body.textContent = item.body)
				);
			}
			return { dom, ignoreMutation: () => true };
		};
	}
});

const LinkView = WikiLink.extend({
	renderHTML: ({ node }) => {
		const target = String(node.attrs.target);
		return ['span', { 'data-wiki': target, class: target ? 'wiki' : 'wiki-missing' }, workspace.byId.get(target)?.title ?? String(node.attrs.title)];
	}
});

/** Der Text nennt die Seite der Datei, angezeigt wird ihr Inhalt. */
const ImageView = ImageNode.extend({
	addAttributes() {
		return {
			...this.parent?.(),
			src: {
				default: null,
				parseHTML: (el) => el.getAttribute('src')?.replace(/^\/api\/v1(\/files\/[0-9a-f-]{36})\/content$/, '$1'),
				renderHTML: ({ src }) => ({ src: String(src ?? '').replace(/^\/files\/[0-9a-f-]{36}$/, '/api/v1$&/content') })
			}
		};
	}
}).configure({ inline: true });

export const interactive = [CodeView, RawView, SnippetView, LinkView, ImageView];
