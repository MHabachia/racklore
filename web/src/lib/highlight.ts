import hljs from 'highlight.js/lib/core';
import type { HLJSApi, Language } from 'highlight.js';
import bash from 'highlight.js/lib/languages/bash';
import css from 'highlight.js/lib/languages/css';
import diff from 'highlight.js/lib/languages/diff';
import dockerfile from 'highlight.js/lib/languages/dockerfile';
import go from 'highlight.js/lib/languages/go';
import ini from 'highlight.js/lib/languages/ini';
import javascript from 'highlight.js/lib/languages/javascript';
import json from 'highlight.js/lib/languages/json';
import lua from 'highlight.js/lib/languages/lua';
import makefile from 'highlight.js/lib/languages/makefile';
import markdown from 'highlight.js/lib/languages/markdown';
import nginx from 'highlight.js/lib/languages/nginx';
import powershell from 'highlight.js/lib/languages/powershell';
import python from 'highlight.js/lib/languages/python';
import sql from 'highlight.js/lib/languages/sql';
import typescript from 'highlight.js/lib/languages/typescript';
import xml from 'highlight.js/lib/languages/xml';
import yaml from 'highlight.js/lib/languages/yaml';

/** Terraform fehlt in highlight.js, daher eine kleine eigene Beschreibung für HCL. */
const hcl = (h: HLJSApi): Language => ({
	name: 'HCL',
	aliases: ['terraform', 'tf', 'hcl'],
	keywords: { keyword: 'resource data variable output provider module locals terraform backend for_each count for in if dynamic', literal: 'true false null' },
	contains: [
		h.HASH_COMMENT_MODE, h.C_LINE_COMMENT_MODE, h.C_BLOCK_COMMENT_MODE, h.NUMBER_MODE,
		{ scope: 'string', begin: '"', end: '"', contains: [h.BACKSLASH_ESCAPE, { scope: 'subst', begin: /\$\{/, end: /\}/ }] },
		{ scope: 'attr', begin: /^\s*[\w-]+(?=\s*=[^=])/ }
	]
});

for (const [name, language] of Object.entries({ bash, css, diff, dockerfile, go, hcl, ini, javascript, json, lua, makefile, markdown, nginx, powershell, python, sql, typescript, xml, yaml }))
	hljs.registerLanguage(name, language);
hljs.registerAliases(['compose', 'docker-compose', 'ansible'], { languageName: 'yaml' });
hljs.registerAliases(['conf', 'systemd', 'env', 'wireguard'], { languageName: 'ini' });
hljs.registerAliases(['caddyfile', 'caddy'], { languageName: 'nginx' });

/** Vorschläge im Editor, benannt nach dem, was im Homelab vorkommt. */
export const languages = ['bash', 'yaml', 'compose', 'ansible', 'nginx', 'caddyfile', 'terraform', 'dockerfile', 'ini', 'json', 'python', 'powershell', 'go', 'javascript', 'typescript', 'sql', 'xml', 'lua', 'makefile', 'diff', 'markdown', 'mermaid'];

const MAX = 100_000; // darüber würde das Einfärben spürbar bremsen

/** Liefert maskiertes HTML mit Farbklassen oder null, wenn die Sprache unbekannt ist. */
export function highlight(code: string, language: string): string | null {
	if (!language || code.length > MAX || !hljs.getLanguage(language)) return null;
	return hljs.highlight(code, { language, ignoreIllegals: true }).value;
}
