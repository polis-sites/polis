// SPDX-License-Identifier: Apache-2.0
// A polis post or comment is markdown with a frontmatter block: `---`, lines
// of `key: value`, `---`. One level of nesting is used (the `license:` block,
// its children indented by two spaces). Keys match at column 0; an indented
// line belongs to the block above it. This reads exactly that, nothing more.

/**
 * Split a polis markdown file into its frontmatter and its body.
 * @param {string} text the file's text
 * @returns {{ frontmatter: Record<string, string | Record<string, string>>, body: string }}
 * @example
 * const { frontmatter, body } = parse(await (await fetch(post.source)).text());
 * frontmatter.title; frontmatter.license['train-ai'];
 */
export function parse(text) {
  const src = String(text).replace(/\r\n/g, '\n');
  if (!src.startsWith('---\n')) return { frontmatter: {}, body: src };
  const end = src.indexOf('\n---', 4);
  if (end < 0) return { frontmatter: {}, body: src };
  const block = src.slice(4, end);
  let body = src.slice(end + 4);
  if (body.startsWith('\n')) body = body.slice(1);

  /** @type {Record<string, any>} */
  const fm = {};
  let parent = null;
  for (const line of block.split('\n')) {
    if (!line.trim()) continue;
    const nested = /^\s+/.test(line);
    const m = line.trim().match(/^([A-Za-z0-9_.-]+):\s*(.*)$/);
    if (!m) continue;
    const [, key, raw] = m;
    const value = unquote(raw);
    if (nested && parent) {
      fm[parent][key] = value;
    } else if (!nested) {
      if (value === '') { fm[key] = {}; parent = key; } else { fm[key] = value; parent = null; }
    }
  }
  return { frontmatter: fm, body };
}

function unquote(v) {
  const s = v.trim();
  if ((s.startsWith('"') && s.endsWith('"')) || (s.startsWith("'") && s.endsWith("'"))) return s.slice(1, -1);
  return s;
}
