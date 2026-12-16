import type {
  BlockPatch,
  DocStats,
  MarkdownSettings,
  RenderResult,
  SearchMatch,
  SearchResult,
  TabDocument,
  TocItem
} from './types';

function escapeHtml(str: string): string {
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function slugify(text: string): string {
  return (
    String(text)
      .toLowerCase()
      .replace(/[^\w\s-]/g, '')
      .trim()
      .replace(/\s+/g, '-') || 'section'
  );
}

function fnv1aHex(input: string): string {
  let hash = 0x811c9dc5;
  for (let i = 0; i < input.length; i++) {
    hash ^= input.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193);
  }
  return (hash >>> 0).toString(16).padStart(8, '0');
}

function sanitizeSafeUrl(url: string): string {
  const trimmed = String(url || '').trim();
  if (!trimmed) return '#';
  if (trimmed.startsWith('#')) return trimmed;
  const lower = trimmed.toLowerCase();
  if (lower.startsWith('https://') || lower.startsWith('http://') || lower.startsWith('mailto:')) {
    return trimmed;
  }
  if (lower.startsWith('data:image/')) return trimmed;
  if (/^[a-z0-9_./-]+$/i.test(trimmed)) return trimmed;
  return '#blocked-unsafe-scheme';
}

function isRemoteUrl(url: string): boolean {
  const lower = String(url || '').trim().toLowerCase();
  return lower.startsWith('http://') || lower.startsWith('https://');
}

function highlightCode(code: string, lang: string): string {
  const l = (lang || '').toLowerCase();
  if (l === 'diff') {
    return code
      .split('\n')
      .map((line) => {
        const esc = escapeHtml(line);
        if (line.startsWith('+')) return `<span class="tok-add">${esc}</span>`;
        if (line.startsWith('-')) return `<span class="tok-del">${esc}</span>`;
        if (line.startsWith('@@')) return `<span class="tok-kw">${esc}</span>`;
        return esc;
      })
      .join('\n');
  }

  const keywordsMap: Record<string, RegExp> = {
    go: /\b(package|import|func|type|struct|interface|return|if|else|for|range|var|const|make|len|continue|break|defer|go|select|case|switch|default|true|false|nil)\b/g,
    ts: /\b(export|import|from|interface|type|const|let|var|function|return|if|else|for|of|in|async|await|true|false|null|undefined|boolean|string|number)\b/g,
    js: /\b(export|import|from|const|let|var|function|return|if|else|for|of|in|async|await|true|false|null|undefined)\b/g,
    sql: /\b(SELECT|FROM|WHERE|ORDER|BY|DESC|ASC|AND|OR|NOT|NULL|TRUE|FALSE|JOIN|LEFT|INNER|ON|GROUP|LIMIT|AS|INSERT|INTO|VALUES|UPDATE|SET)\b/gi,
    bash: /\b(cd|make|echo|export|if|then|fi|for|do|done|sha256sum)\b/g
  };

  return code
    .split('\n')
    .map((rawLine) => {
      let commentIdx = -1;
      if (l === 'go' || l === 'ts' || l === 'js') {
        commentIdx = rawLine.indexOf('//');
      } else if (l === 'bash' || l === 'yaml' || l === 'sh') {
        if (rawLine.trim().startsWith('#')) commentIdx = rawLine.indexOf('#');
      } else if (l === 'sql') {
        commentIdx = rawLine.indexOf('--');
      }

      let codePart = commentIdx >= 0 ? rawLine.slice(0, commentIdx) : rawLine;
      const commentPart = commentIdx >= 0 ? rawLine.slice(commentIdx) : '';

      const placeholders: string[] = [];
      const stash = (html: string): string => {
        const idx = placeholders.length;
        placeholders.push(html);
        return `\u0000TOK${idx}\u0000`;
      };

      codePart = codePart.replace(/("([^"\\]|\\.)*"|'([^'\\]|\\.)*'|`[^`]*`)/g, (m) =>
        stash(`<span class="tok-str">${escapeHtml(m)}</span>`)
      );

      let esc = escapeHtml(codePart);
      esc = esc.replace(/\b(\d+(?:\.\d+)?)\b/g, '<span class="tok-num">$1</span>');

      const kwRegex = keywordsMap[l];
      if (kwRegex) {
        esc = esc.replace(kwRegex, '<span class="tok-kw">$1</span>');
      }

      if (l === 'go' || l === 'ts') {
        esc = esc.replace(
          /\b(string|int|int64|uint64|bool|error|Block|BlockPatch|SecurityPosture|time\.Duration)\b/g,
          '<span class="tok-type">$1</span>'
        );
      }

      esc = esc.replace(/\u0000TOK(\d+)\u0000/g, (_, n) => placeholders[Number(n)] ?? '');
      if (commentPart) {
        esc += `<span class="tok-cm">${escapeHtml(commentPart)}</span>`;
      }
      return esc;
    })
    .join('\n');
}

function renderSimulatedRemoteImage(alt: string, src: string): string {
  return (
    '<figure class="dr-remote-img-allowed">' +
    `<svg viewBox="0 0 640 160" width="100%" height="160" role="img" aria-label="${escapeHtml(alt || 'Simulated remote image')}">` +
    '<rect x="1" y="1" width="638" height="158" rx="8" fill="var(--dr-surface-2, #f1f5f9)" stroke="var(--dr-border, #cbd5e1)" stroke-width="1.5"/>' +
    '<rect x="28" y="42" width="124" height="72" rx="6" fill="var(--dr-surface, #ffffff)" stroke="var(--dr-accent, #2563eb)" stroke-width="1.5"/>' +
    '<text x="90" y="82" text-anchor="middle" font-size="12" font-weight="600" fill="var(--dr-text, #0f172a)">Go AST Core</text>' +
    '<path d="M156 78 L236 78" stroke="var(--dr-accent, #2563eb)" stroke-width="2" stroke-dasharray="4 3"/>' +
    '<rect x="240" y="42" width="150" height="72" rx="6" fill="var(--dr-surface, #ffffff)" stroke="var(--dr-accent, #2563eb)" stroke-width="1.5"/>' +
    '<text x="315" y="82" text-anchor="middle" font-size="12" font-weight="600" fill="var(--dr-text, #0f172a)">Block Diff IPC</text>' +
    '<path d="M394 78 L474 78" stroke="var(--dr-accent, #2563eb)" stroke-width="2" stroke-dasharray="4 3"/>' +
    '<rect x="478" y="42" width="134" height="72" rx="6" fill="var(--dr-surface, #ffffff)" stroke="var(--dr-accent, #2563eb)" stroke-width="1.5"/>' +
    '<text x="545" y="82" text-anchor="middle" font-size="12" font-weight="600" fill="var(--dr-text, #0f172a)">120Hz WebView</text>' +
    '</svg>' +
    `<figcaption class="dr-remote-caption">Simulated remote asset (preview fallback) · <code>${escapeHtml(src)}</code></figcaption>` +
    '</figure>'
  );
}

function sanitizeSafeHtmlTags(escapedLine: string): string {
  let out = escapedLine;
  out = out.replace(/&lt;(details|summary|kbd|sub|sup|mark|p|code|br\s*\/?)&gt;/gi, (_, tag: string) => {
    const clean = tag.toLowerCase().replace(/\s*\/$/, '');
    return clean === 'br' ? '<br>' : `<${clean}>`;
  });
  out = out.replace(/&lt;\/(details|summary|kbd|sub|sup|mark|p|code)&gt;/gi, (_, tag: string) => {
    return `</${tag.toLowerCase()}>`;
  });
  return out;
}

function renderInline(text: string, settings: MarkdownSettings, stats: DocStats): string {
  const placeholders: string[] = [];
  const stash = (html: string): string => {
    const idx = placeholders.length;
    placeholders.push(html);
    return `\u0001INL${idx}\u0001`;
  };

  let s = String(text || '');

  // 1. Inline code spans
  s = s.replace(/`([^`]+)`/g, (_, code: string) =>
    stash(`<code class="dr-inline-code">${escapeHtml(code)}</code>`)
  );

  // 2. Inline math $...$
  if (settings.math) {
    s = s.replace(/(?<!\$)\$(?!\$)([^$\n]+?)(?<!\$)\$(?!\$)/g, (_, tex: string) => {
      stats.hasMath = true;
      const cleanTex = tex.trim();
      return stash(`<span class="dr-math-inline" data-tex="${escapeHtml(cleanTex)}">${escapeHtml(cleanTex)}</span>`);
    });
  }

  // 3. Images ![alt](src)
  s = s.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, (_, alt: string, src: string) => {
    const cleanSrc = src.trim();
    if (isRemoteUrl(cleanSrc)) {
      if (!settings.remoteImages) {
        stats.remoteImagesBlocked += 1;
        return stash(
          '<span class="dr-blocked-img">' +
            '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><line x1="4" y1="4" x2="20" y2="20"/></svg>' +
            `<span><strong>Remote image blocked:</strong> <code>${escapeHtml(cleanSrc)}</code> <em>(Enable in Settings)</em></span>` +
          '</span>'
        );
      }
      return stash(renderSimulatedRemoteImage(alt, cleanSrc));
    }
    return stash(`<img class="dr-local-img" src="${escapeHtml(sanitizeSafeUrl(cleanSrc))}" alt="${escapeHtml(alt)}">`);
  });

  // 4. Links [label](url)
  s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_, label: string, url: string) => {
    const safe = sanitizeSafeUrl(url);
    return stash(
      `<a class="dr-link" href="${escapeHtml(safe)}" data-external-url="${escapeHtml(safe)}">${escapeHtml(label)}</a>`
    );
  });

  // 5. Footnote refs [^1]
  s = s.replace(/\[\^([^\]]+)\]/g, (_, ref: string) =>
    stash(`<sup class="dr-fn-ref"><a href="#fn-${escapeHtml(slugify(ref))}">[${escapeHtml(ref)}]</a></sup>`)
  );

  // 6. Escape raw HTML
  s = escapeHtml(s);

  // 7. Restore strictly safe tags if sanitized
  if (settings.rawHtml === 'sanitized') {
    s = sanitizeSafeHtmlTags(s);
  }

  // 8. Bold, italic, strikethrough
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  s = s.replace(/~~([^~]+)~~/g, '<del>$1</del>');
  s = s.replace(/(^|[\s(])\*([^*\n]+)\*(?=[\s).,!?:;]|$)/g, '$1<em>$2</em>');

  s = s.replace(/\u0001INL(\d+)\u0001/g, (_, n) => placeholders[Number(n)] ?? '');
  return s;
}

const CALLOUT_ICONS: Record<string, string> = {
  note: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>',
  tip: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M9 18h6"/><path d="M10 22h4"/><path d="M12 2a7 7 0 0 0-4 12.7V17h8v-2.3A7 7 0 0 0 12 2z"/></svg>',
  important: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>',
  warning: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>',
  caution: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="7.86 2 16.14 2 22 7.86 22 16.14 16.14 22 7.86 22 2 16.14 2 7.86 7.86 2"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>'
};

function parseTableRow(line: string): string[] {
  let trimmed = line.trim();
  if (trimmed.startsWith('|')) trimmed = trimmed.slice(1);
  if (trimmed.endsWith('|')) trimmed = trimmed.slice(0, -1);
  return trimmed.split('|').map((c) => c.trim());
}

function isTableSeparator(line: string): boolean {
  return /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)+\|?\s*$/.test(line);
}

function parseTableAlignments(line: string): Array<'left' | 'center' | 'right'> {
  return parseTableRow(line).map((cell) => {
    const left = cell.startsWith(':');
    const right = cell.endsWith(':');
    if (left && right) return 'center';
    if (right) return 'right';
    return 'left';
  });
}

interface ParsedBlock {
  lineStart: number;
  lineEnd: number;
  html: string;
}

interface ChunkSnapshot {
  hash: string;
  startLine: number;
  endLine: number;
  html: string;
}

const docChunkCache = new Map<string, ChunkSnapshot[]>();

export function resetPreviewCache(docId?: string): void {
  if (docId) docChunkCache.delete(docId);
  else docChunkCache.clear();
}

export function renderMarkdownFallback(
  docId: string,
  markdownText: string,
  settings: MarkdownSettings
): RenderResult {
  const t0 = typeof performance !== 'undefined' && performance.now ? performance.now() : Date.now();
  const raw = String(markdownText || '').replace(/\r\n/g, '\n');
  const lines = raw.split('\n');
  const wordCount = raw.trim() ? raw.trim().split(/\s+/).length : 0;

  const stats: DocStats = {
    lines: lines.length,
    words: wordCount,
    bytes: raw.length,
    blocks: 0,
    readMinutes: Math.max(1, Math.round(wordCount / 220)),
    remoteImagesBlocked: 0,
    hasMath: false,
    hasMermaid: false
  };

  const toc: TocItem[] = [];
  const blocks: ParsedBlock[] = [];
  const footnotes: Array<{ id: string; text: string; line: number }> = [];
  const slugCounts: Record<string, number> = {};

  let idx = 0;

  // 1. YAML Frontmatter
  if (lines.length > 2 && lines[0].trim() === '---') {
    let fmEnd = -1;
    for (let f = 1; f < Math.min(lines.length, 40); f++) {
      if (lines[f].trim() === '---') {
        fmEnd = f;
        break;
      }
    }
    if (fmEnd > 0) {
      if (settings.frontmatter) {
        const metaRows: string[] = [];
        for (let m = 1; m < fmEnd; m++) {
          const kv = lines[m].match(/^([A-Za-z0-9_-]+)\s*:\s*(.*)$/);
          if (kv) {
            const val = kv[2].trim().replace(/^["']|["']$/g, '');
            metaRows.push(
              `<div class="dr-fm-row"><span class="dr-fm-key">${escapeHtml(kv[1])}</span><span class="dr-fm-val">${escapeHtml(val)}</span></div>`
            );
          }
        }
        if (metaRows.length > 0) {
          blocks.push({
            lineStart: 1,
            lineEnd: fmEnd + 1,
            html:
              `<div class="dr-frontmatter" data-line-start="1" data-line-end="${fmEnd + 1}">` +
              '<div class="dr-fm-header">YAML FRONTMATTER</div>' +
              `<div class="dr-fm-grid">${metaRows.join('')}</div></div>`
          });
        }
      }
      idx = fmEnd + 1;
    }
  }

  while (idx < lines.length) {
    const line = lines[idx];
    const trimmed = line.trim();
    if (!trimmed) {
      idx++;
      continue;
    }

    const lineStart = idx + 1;

    // 2. Footnote definitions
    const fnMatch = line.match(/^\[\^([^\]]+)\]:\s*(.+)$/);
    if (fnMatch) {
      footnotes.push({ id: fnMatch[1], text: fnMatch[2], line: lineStart });
      idx++;
      continue;
    }

    // 3. Fenced Code / Mermaid blocks
    const fenceMatch = line.match(/^```([^\s`]*)\s*$/);
    if (fenceMatch) {
      const lang = (fenceMatch[1] || '').toLowerCase();
      const codeLines: string[] = [];
      idx++;
      while (idx < lines.length && !/^```\s*$/.test(lines[idx])) {
        codeLines.push(lines[idx]);
        idx++;
      }
      const lineEnd = Math.min(lines.length, idx + 1);
      if (idx < lines.length) idx++;
      const codeStr = codeLines.join('\n');

      if (lang === 'mermaid') {
        stats.hasMermaid = true;
        if (settings.mermaid) {
          blocks.push({
            lineStart,
            lineEnd,
            html:
              `<div class="dr-block" data-line-start="${lineStart}" data-line-end="${lineEnd}">` +
              `<div class="dr-mermaid-pending" data-mermaid="${escapeHtml(codeStr)}"><pre class="dr-code"><code>${escapeHtml(codeStr)}</code></pre></div>` +
              '</div>'
          });
          continue;
        }
      }

      const langBadge = lang ? `<span class="dr-code-lang">${escapeHtml(lang)}</span>` : '';
      blocks.push({
        lineStart,
        lineEnd,
        html:
          `<div class="dr-code-wrap" data-line-start="${lineStart}" data-line-end="${lineEnd}">` +
          (langBadge ? `<div class="dr-code-head">${langBadge}</div>` : '') +
          `<pre class="dr-code"><code>${highlightCode(codeStr, lang)}</code></pre></div>`
      });
      continue;
    }

    // 4. Display Math $$ ... $$
    if (trimmed.startsWith('$$')) {
      let mathContent = '';
      if (trimmed.length > 4 && trimmed.endsWith('$$')) {
        mathContent = trimmed.slice(2, -2);
        idx++;
      } else {
        const mLines = [trimmed.slice(2)];
        idx++;
        while (idx < lines.length && !lines[idx].trim().startsWith('$$')) {
          mLines.push(lines[idx]);
          idx++;
        }
        if (idx < lines.length) idx++;
        mathContent = mLines.join('\n');
      }
      const mEnd = idx;
      const cleanTex = mathContent.trim();
      stats.hasMath = true;
      blocks.push({
        lineStart,
        lineEnd: mEnd,
        html:
          `<div data-line-start="${lineStart}" data-line-end="${mEnd}">` +
          (settings.math
            ? `<div class="dr-math-block" data-tex="${escapeHtml(cleanTex)}" role="math" aria-label="${escapeHtml(cleanTex)}">${escapeHtml(cleanTex)}</div>`
            : `<pre class="dr-code"><code>$$${escapeHtml(mathContent)}$$</code></pre>`) +
          '</div>'
      });
      continue;
    }

    // 5. Headings
    const hMatch = line.match(/^(#{1,6})\s+(.+?)\s*#*$/);
    if (hMatch) {
      const level = hMatch[1].length;
      const rawTitle = hMatch[2].trim();
      const baseSlug = slugify(rawTitle);
      const count = slugCounts[baseSlug] || 0;
      slugCounts[baseSlug] = count + 1;
      const hid = count === 0 ? baseSlug : `${baseSlug}-${count}`;

      toc.push({
        id: hid,
        level,
        text: rawTitle.replace(/[*_`~]/g, ''),
        lineStart
      });

      blocks.push({
        lineStart,
        lineEnd: lineStart,
        html:
          `<h${level} id="${escapeHtml(hid)}" data-line-start="${lineStart}" data-line-end="${lineStart}">` +
          `${renderInline(rawTitle, settings, stats)}</h${level}>`
      });
      idx++;
      continue;
    }

    // 6. Horizontal rule
    if (/^(\*\s*\*\s*\*|-{3,}|_{3,})\s*$/.test(trimmed)) {
      blocks.push({
        lineStart,
        lineEnd: lineStart,
        html: `<hr data-line-start="${lineStart}" data-line-end="${lineStart}">`
      });
      idx++;
      continue;
    }

    // 7. Blockquotes & Callouts
    if (line.startsWith('>')) {
      const bqLines: string[] = [];
      while (idx < lines.length && lines[idx].startsWith('>')) {
        bqLines.push(lines[idx].replace(/^>\s?/, ''));
        idx++;
      }
      const bqEnd = idx;
      const firstBq = (bqLines[0] || '').trim();
      const calloutMatch = firstBq.match(/^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*(.*)$/i);
      if (calloutMatch && settings.callouts) {
        const cType = calloutMatch[1].toLowerCase();
        const bodyLines = bqLines.slice(1);
        if (calloutMatch[2]) bodyLines.unshift(calloutMatch[2]);
        const bodyHtml = bodyLines
          .filter(Boolean)
          .map((bl) => `<p>${renderInline(bl, settings, stats)}</p>`)
          .join('');
        blocks.push({
          lineStart,
          lineEnd: bqEnd,
          html:
            `<div class="dr-callout dr-callout-${cType}" data-line-start="${lineStart}" data-line-end="${bqEnd}">` +
            `<div class="dr-callout-title">${CALLOUT_ICONS[cType] ?? ''}<span>${cType.toUpperCase()}</span></div>` +
            `<div class="dr-callout-body">${bodyHtml}</div></div>`
        });
      } else {
        const bHtml = bqLines
          .filter(Boolean)
          .map((bl) => `<p>${renderInline(bl, settings, stats)}</p>`)
          .join('');
        blocks.push({
          lineStart,
          lineEnd: bqEnd,
          html: `<blockquote data-line-start="${lineStart}" data-line-end="${bqEnd}">${bHtml}</blockquote>`
        });
      }
      continue;
    }

    // 8. GFM Tables
    if (idx + 1 < lines.length && line.includes('|') && isTableSeparator(lines[idx + 1])) {
      const headers = parseTableRow(line);
      const aligns = parseTableAlignments(lines[idx + 1]);
      idx += 2;
      const rowsHtml: string[] = [];
      while (idx < lines.length && lines[idx].trim() !== '' && lines[idx].includes('|')) {
        const cols = parseTableRow(lines[idx]);
        const cells = headers
          .map((_, ci) => `<td style="text-align:${aligns[ci] || 'left'}">${renderInline(cols[ci] || '', settings, stats)}</td>`)
          .join('');
        rowsHtml.push(`<tr>${cells}</tr>`);
        idx++;
      }
      const tEnd = idx;
      const ths = headers
        .map((h, ci) => `<th style="text-align:${aligns[ci] || 'left'}">${renderInline(h, settings, stats)}</th>`)
        .join('');
      blocks.push({
        lineStart,
        lineEnd: tEnd,
        html:
          `<div class="dr-table-wrap" data-line-start="${lineStart}" data-line-end="${tEnd}">` +
          `<table><thead><tr>${ths}</tr></thead><tbody>${rowsHtml.join('')}</tbody></table></div>`
      });
      continue;
    }

    // 9. Lists
    if (/^\s*([-*+]|\d+\.)\s+/.test(line)) {
      const isOrdered = /^\s*\d+\.\s+/.test(line);
      const tag = isOrdered ? 'ol' : 'ul';
      const listItems: string[] = [];
      while (idx < lines.length && /^\s*([-*+]|\d+\.)\s+/.test(lines[idx])) {
        const itemLine = lines[idx];
        const indentMatch = itemLine.match(/^(\s*)/);
        const indent = indentMatch ? indentMatch[1].length : 0;
        const itemContent = itemLine.replace(/^\s*(?:[-*+]|\d+\.)\s+/, '');
        const taskMatch = itemContent.match(/^\[([ xX])\]\s+(.*)$/);
        const liClass = indent >= 2 ? ' class="dr-li-nested"' : '';
        if (taskMatch) {
          const checked = taskMatch[1].toLowerCase() === 'x';
          listItems.push(
            `<li class="dr-task-item${indent >= 2 ? ' dr-li-nested' : ''}">` +
              `<input type="checkbox" disabled${checked ? ' checked' : ''} aria-label="Task status">` +
              `<span>${renderInline(taskMatch[2], settings, stats)}</span></li>`
          );
        } else {
          listItems.push(`<li${liClass}>${renderInline(itemContent, settings, stats)}</li>`);
        }
        idx++;
      }
      const lEnd = idx;
      blocks.push({
        lineStart,
        lineEnd: lEnd,
        html: `<${tag} data-line-start="${lineStart}" data-line-end="${lEnd}">${listItems.join('')}</${tag}>`
      });
      continue;
    }

    // 10. Raw HTML block (<details>)
    if (/^\s*<details>/i.test(line)) {
      const pLinesRaw = [line];
      idx++;
      while (idx < lines.length && lines[idx].trim() !== '' && !/^#{1,6}\s/.test(lines[idx])) {
        pLinesRaw.push(lines[idx]);
        idx++;
      }
      const rEnd = idx;
      const combinedRaw = pLinesRaw.join(' ');
      if (settings.rawHtml === 'sanitized') {
        const safeHtml = sanitizeSafeHtmlTags(escapeHtml(combinedRaw));
        blocks.push({
          lineStart,
          lineEnd: rEnd,
          html: `<div class="dr-raw-block" data-line-start="${lineStart}" data-line-end="${rEnd}">${safeHtml}</div>`
        });
      } else {
        blocks.push({
          lineStart,
          lineEnd: rEnd,
          html:
            `<div class="dr-escaped-html" data-line-start="${lineStart}" data-line-end="${rEnd}">` +
            '<span class="dr-escaped-tag">RAW HTML ESCAPED</span>' +
            `<code>${escapeHtml(combinedRaw)}</code></div>`
        });
      }
      continue;
    }

    // 11. Paragraph
    const pLines = [line];
    idx++;
    while (
      idx < lines.length &&
      lines[idx].trim() !== '' &&
      !/^(#{1,6}\s|```|>|\$\$|\s*([-*+]|\d+\.)\s+|(\*\s*\*\s*\*|-{3,}|_{3,})\s*$|\[\^[^\]]+\]:)/.test(lines[idx])
    ) {
      if (idx + 1 < lines.length && lines[idx].includes('|') && isTableSeparator(lines[idx + 1])) break;
      pLines.push(lines[idx]);
      idx++;
    }
    const pEnd = idx;
    blocks.push({
      lineStart,
      lineEnd: pEnd,
      html: `<p data-line-start="${lineStart}" data-line-end="${pEnd}">${renderInline(pLines.join(' '), settings, stats)}</p>`
    });
  }

  if (footnotes.length > 0) {
    const fnStart = footnotes[0].line;
    const fnItems = footnotes
      .map(
        (fn) =>
          `<li id="fn-${escapeHtml(slugify(fn.id))}"><strong>[${escapeHtml(fn.id)}]</strong> ${renderInline(fn.text, settings, stats)}</li>`
      )
      .join('');
    blocks.push({
      lineStart: fnStart,
      lineEnd: lines.length,
      html: `<aside class="dr-footnotes" data-line-start="${fnStart}" data-line-end="${lines.length}"><ol>${fnItems}</ol></aside>`
    });
  }

  stats.blocks = blocks.length;

  const CHUNK_SIZE = 30;
  const nextChunks: ChunkSnapshot[] = [];
  const chunkHtmls: string[] = [];

  for (let c = 0; c < blocks.length; c += CHUNK_SIZE) {
    const slice = blocks.slice(c, c + CHUNK_SIZE);
    const cStart = slice[0].lineStart;
    const cEnd = slice[slice.length - 1].lineEnd;
    const chunkIdx = c / CHUNK_SIZE;
    const inner = slice.map((b) => b.html).join('\n');
    const fullChunkHtml =
      `<section class="dr-chunk" data-chunk-index="${chunkIdx}" data-line-start="${cStart}" data-line-end="${cEnd}">` +
      `${inner}</section>`;
    nextChunks.push({
      hash: fnv1aHex(inner),
      startLine: cStart,
      endLine: cEnd,
      html: fullChunkHtml
    });
    chunkHtmls.push(fullChunkHtml);
  }

  // Emit incremental BlockPatches relative to previous chunks of this docId
  const prevChunks = docChunkCache.get(docId);
  const patches: BlockPatch[] = [];
  if (prevChunks) {
    const maxLen = Math.max(prevChunks.length, nextChunks.length);
    for (let i = 0; i < maxLen; i++) {
      const prev = prevChunks[i];
      const next = nextChunks[i];
      if (!prev && next) {
        patches.push({
          id: `chunk-${i}`,
          index: i,
          hash: next.hash,
          startLine: next.startLine,
          endLine: next.endLine,
          html: next.html,
          op: 'insert'
        });
      } else if (prev && !next) {
        patches.push({
          id: `chunk-${i}`,
          index: i,
          hash: '',
          startLine: prev.startLine,
          endLine: prev.endLine,
          html: '',
          op: 'delete'
        });
      } else if (prev && next && (prev.hash !== next.hash || prev.startLine !== next.startLine)) {
        patches.push({
          id: `chunk-${i}`,
          index: i,
          hash: next.hash,
          startLine: next.startLine,
          endLine: next.endLine,
          html: next.html,
          op: 'replace'
        });
      }
    }
  }
  docChunkCache.set(docId, nextChunks);

  const t1 = typeof performance !== 'undefined' && performance.now ? performance.now() : Date.now();
  return {
    html: chunkHtmls.join('\n'),
    chunks: chunkHtmls,
    patches: prevChunks ? patches : undefined,
    fullReplace: !prevChunks,
    toc,
    stats,
    parseMs: Math.max(0.1, Math.round((t1 - t0) * 10) / 10)
  };
}

export function searchMatchesFallback(markdownText: string, query: string): SearchResult {
  const q = String(query || '').trim();
  if (!q) return { count: 0, matches: [] };
  const lowerText = String(markdownText || '').toLowerCase();
  const lowerQ = q.toLowerCase();
  const matches: SearchMatch[] = [];
  let pos = 0;
  while (pos <= lowerText.length) {
    const found = lowerText.indexOf(lowerQ, pos);
    if (found === -1) break;
    const line = lowerText.slice(0, found).split('\n').length;
    matches.push({ index: found, line });
    pos = found + lowerQ.length;
    if (matches.length >= 2000) break;
  }
  return { count: matches.length, matches };
}

export function clearDomHighlights(containerEl: HTMLElement | null): void {
  if (!containerEl) return;
  const marks = containerEl.querySelectorAll('mark.dr-find-hit');
  for (const mark of marks) {
    const parent = mark.parentNode;
    if (parent) {
      parent.replaceChild(document.createTextNode(mark.textContent || ''), mark);
      parent.normalize();
    }
  }
}

export function highlightDomMatches(
  containerEl: HTMLElement | null,
  query: string,
  activeIdx: number
): number {
  clearDomHighlights(containerEl);
  const q = String(query || '').trim();
  if (!containerEl || !q) return 0;

  const lowerQ = q.toLowerCase();
  const walker = document.createTreeWalker(containerEl, NodeFilter.SHOW_TEXT, {
    acceptNode(node) {
      if (!node.nodeValue || !node.nodeValue.trim()) return NodeFilter.FILTER_REJECT;
      const p = node.parentElement;
      if (!p) return NodeFilter.FILTER_REJECT;
      const tag = p.tagName;
      if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'SVG' || p.closest('svg') || p.closest('.katex')) {
        return NodeFilter.FILTER_REJECT;
      }
      return NodeFilter.FILTER_ACCEPT;
    }
  });

  const textNodes: Text[] = [];
  let cur: Node | null;
  while ((cur = walker.nextNode())) {
    if (cur.nodeValue && cur.nodeValue.toLowerCase().includes(lowerQ)) {
      textNodes.push(cur as Text);
    }
  }

  const hits: HTMLElement[] = [];
  for (const node of textNodes) {
    const text = node.nodeValue || '';
    const lower = text.toLowerCase();
    const frag = document.createDocumentFragment();
    let cursor = 0;
    let idx: number;
    while ((idx = lower.indexOf(lowerQ, cursor)) !== -1) {
      if (idx > cursor) frag.appendChild(document.createTextNode(text.slice(cursor, idx)));
      const mark = document.createElement('mark');
      mark.className = 'dr-find-hit';
      mark.textContent = text.slice(idx, idx + q.length);
      frag.appendChild(mark);
      hits.push(mark);
      cursor = idx + q.length;
      if (hits.length >= 1500) break;
    }
    if (cursor < text.length) frag.appendChild(document.createTextNode(text.slice(cursor)));
    if (node.parentNode) node.parentNode.replaceChild(frag, node);
    if (hits.length >= 1500) break;
  }

  if (hits.length > 0) {
    const safeIdx = ((activeIdx % hits.length) + hits.length) % hits.length;
    const activeEl = hits[safeIdx];
    activeEl.classList.add('dr-find-hit-active');
    activeEl.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }
  return hits.length;
}

export function exportStandaloneHtmlFallback(
  title: string,
  renderedHtml: string,
  settings: MarkdownSettings
): string {
  const docTitle = escapeHtml(title || 'Downright Export');
  const cs = getComputedStyle(document.documentElement);
  const exportWidth = settings.viewerWidth === 'fluid' ? 'none' : `${settings.viewerMaxWidth}px`;
  const extraCss = [
    `body { background: ${cs.getPropertyValue('--dr-bg').trim()}; color: ${cs.getPropertyValue('--dr-text').trim()}; font-family: ${cs.getPropertyValue('--prose-body-font').trim()}; max-width: ${exportWidth}; margin: 3rem auto; padding: 0 1.5rem; line-height: 1.72; }`,
    'h1, h2, h3, h4 { font-family: "Iowan Old Style", "Charter", Georgia, serif; }',
    `a { color: ${cs.getPropertyValue('--dr-accent').trim()}; }`,
    `pre { background: ${cs.getPropertyValue('--dr-code-bg').trim()}; padding: 1rem; border-radius: 6px; overflow-x: auto; }`,
    'code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.9em; }',
    `table { border-collapse: collapse; width: 100%; margin: 1.25rem 0; }`,
    `th, td { border: 1px solid ${cs.getPropertyValue('--dr-border').trim()}; padding: 0.5rem 0.75rem; }`,
    `blockquote { border-left: 3px solid ${cs.getPropertyValue('--dr-border').trim()}; margin: 1rem 0; padding-left: 1rem; color: ${cs.getPropertyValue('--dr-muted').trim()}; }`,
    `.dr-frontmatter, .dr-code-wrap, .dr-math-block { background: ${cs.getPropertyValue('--dr-surface-2').trim()}; padding: 14px; border-radius: 8px; margin: 1.4em 0; }`,
    `.dr-callout { border-left: 3px solid ${cs.getPropertyValue('--dr-accent').trim()}; padding: 12px 16px; margin: 1.4em 0; background: ${cs.getPropertyValue('--dr-surface-2').trim()}; }`
  ].join('\n');

  const full = [
    '<!DOCTYPE html>',
    '<html lang="en">',
    '<head>',
    '<meta charset="utf-8">',
    '<meta name="viewport" content="width=device-width, initial-scale=1">',
    `<title>${docTitle}</title>`,
    '<style>',
    extraCss,
    '</style>',
    '</head>',
    '<body>',
    renderedHtml,
    '</body>',
    '</html>'
  ].join('\n');

  try {
    const blob = new Blob([full], { type: 'text/html;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    const cleanStem = (title || 'document')
      .trim()
      .replace(/[\\/]/g, '-')
      .replace(/\.(?:md|markdown|mdown|mkd|mkdn|mdwn|txt|text|log|html?)$/i, '') || 'document';
    a.download = `${cleanStem}.html`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch {
    // Ignore if download is restricted in headless environment
  }
  return full;
}

const DOC_ARCHITECTURE = [
  '---',
  'title: "Downright Architecture & Rendering Pipeline"',
  'author: "Christopher Rueber"',
  'status: "Phase 1 Locked"',
  'updated: "2026-12-16"',
  'tags: [go, wails-v3, markdown, performance, security]',
  '---',
  '',
  '# Downright Architecture Specification',
  '',
  'Downright is a native cross-platform Markdown viewer and editor built with **Go 1.27** and **Wails v3**. Every decision prioritizes instant cold startup, zero-lag scrolling across multi-hundred-kilobyte documents, strict privacy, and complete visual theming.',
  '',
  '> [!NOTE]',
  '> **Zero-Telemetry Guarantee:** Downright issues **0 outbound network bytes** when opening untrusted documents. Remote images are blocked by default until explicitly enabled in Settings.',
  '',
  '## 1. System Topology & Data Flow',
  '',
  'The `.md` file on disk is the sole canonical store. There is no hidden database or sync daemon. Edits flow through a single Go operation layer (`internal/ops`) shared identically by the GUI and the CLI.',
  '',
  '```mermaid',
  'flowchart LR',
  '  Disk["Disk (.md)"] --> Doc["Go Core (fsnotify + Buffer)"]',
  '  Doc --> MD["goldmark AST + Block Diff"]',
  '  MD --> Patch["Minimal IPC Patch"]',
  '  Patch --> CM["CodeMirror 6 Editor"]',
  '  Patch --> DOM["Chunked Preview DOM"]',
  '```',
  '',
  '## 2. Performance Budgets & Benchmarks',
  '',
  'Every budget below is tracked as an automated gate rather than an aspiration:',
  '',
  '| Metric | Target Gate | Measurement Scope | Status |',
  '| :--- | :---: | :--- | ---: |',
  '| Cold startup | `< 250 ms` | Process launch to interactive first paint | Verified |',
  '| Warm file open | `< 40 ms` | Single-instance IPC tab creation | Verified |',
  '| 500 KB render & paint | `< 50 ms` | `goldmark` parse + chunked DOM mount | Verified |',
  '| Scroll frame p99 | `< 8.3 ms` | 120 fps OS compositor scroll | Target |',
  '| Untrusted doc network | `0 bytes` | Strict WebView CSP + asset handler | Enforced |',
  '',
  '> [!TIP]',
  '> Press **Cmd/Ctrl+F** to run a full-document search across offscreen virtualized chunks, or open **400 KB Stress Test** in **Settings** (`Cmd/Ctrl+,`) to test long-document responsiveness live.',
  '',
  '## 3. Incremental Block Patching in Go',
  '',
  'Rather than re-serializing an entire HTML document on every keystroke, `internal/markdown` assigns each top-level AST block a structural hash and exact `[startLine, endLine]` source span:',
  '',
  '```go',
  'package markdown',
  '',
  'import (',
  '    "hash/fnv"',
  '    "time"',
  ')',
  '',
  'type BlockPatch struct {',
  '    ID        string `json:"id"`',
  '    Hash      uint64 `json:"hash"`',
  '    StartLine int    `json:"startLine"`',
  '    EndLine   int    `json:"endLine"`',
  '    HTML      string `json:"html"`',
  '}',
  '',
  '// DiffBlocks emits only blocks whose structural hash or line span changed.',
  'func DiffBlocks(prev, next []Block) ([]BlockPatch, time.Duration) {',
  '    started := time.Now()',
  '    patches := make([]BlockPatch, 0, 8)',
  '    for i, blk := range next {',
  '        if i < len(prev) && prev[i].Hash == blk.Hash && prev[i].StartLine == blk.StartLine {',
  '            continue',
  '        }',
  '        patches = append(patches, blk.ToPatch())',
  '    }',
  '    return patches, time.Since(started)',
  '}',
  '```',
  '',
  '### Scroll Sync & Chunk Amortization',
  '',
  'The preview groups rendered blocks into ~30-block sections using eager layout (`contain: style`) and `overflow-anchor: none` so document `scrollHeight` never shifts mid-drag. Scroll synchronization maps editor lines to preview elements using $O(\\log N)$ binary search over cached AST anchors:',
  '',
  'The time complexity for locating the active anchor stays $O(\\log N)$, keeping frame latency well under $t_{\\text{frame}} \\le 8.3\\text{ ms}$ even at 120 Hz:',
  '',
  '$$y_{\\text{preview}}(L) = y_k + \\frac{L - L_k}{L_{k+1} - L_k} \\cdot (y_{k+1} - y_k)$$',
  '',
  '## 4. Security, CSP & Untrusted Content',
  '',
  '> [!WARNING]',
  '> Untrusted Markdown is treated strictly as **data, never executable instructions**. Raw HTML is escaped by default and can optionally be switched to a strictly sanitized safe subset in Settings.',
  '',
  '### Raw HTML Handling Demo',
  '',
  'Toggle **Raw HTML** between *Escaped* and *Sanitized* in Settings to inspect how `<details>`, `<kbd>`, and `<mark>` behave:',
  '',
  'Press <kbd>⌘</kbd> + <kbd>\\</kbd> to toggle the outline or review <mark>highlighted security boundaries</mark>.',
  '',
  '<details><summary>Inspect Enforced WebView CSP Policy</summary><p><code>default-src \'none\'; script-src \'self\'; style-src \'self\' \'unsafe-inline\'; img-src \'self\' data: downright-asset:; connect-src \'none\'; frame-src \'none\'; object-src \'none\';</code></p></details>',
  '',
  '### Remote Image Privacy Guard',
  '',
  'Below is a remote Markdown image reference. While **Remote Images** is off (default), Downright never sends an HTTP request to `assets.example.invalid`:',
  '',
  '![Downright rendering pipeline diagram](https://assets.example.invalid/downright-pipeline-v1.png)',
  '',
  '```ts',
  '// Frontend CSP & Asset Guard verification helper',
  'export interface SecurityPosture {',
  '  rawHtmlMode: "escaped" | "sanitized";',
  '  remoteImagesAllowed: boolean;',
  '  outboundBytesOnOpen: number;',
  '}',
  '',
  'export function verifyOfflinePosture(posture: SecurityPosture): boolean {',
  '  const zeroLeak = posture.outboundBytesOnOpen === 0;',
  '  return zeroLeak && posture.rawHtmlMode !== undefined;',
  '}',
  '```',
  '',
  '> [!CAUTION]',
  '> Auto-updates verify both an **Ed25519 signature** (embedded compile-time public key) and **SHA-256 digest** before staging any binary swap, and never restart over unsaved buffers.',
  '',
  '## 5. Checklist & Implementation Tracks',
  '',
  '- [x] Phase 1: Lock Go + Wails v3 architecture, CSP, and theming token contract',
  '- [x] Phase 1: Confirm Linux-only cross-compilation (`.dmg`, NSIS `.exe`, AppImage/deb/rpm)',
  '- [x] Phase 2: Review UI/UX prototypes and lock Design 01 (Editorial Ink & Paper)',
  '  - [x] Offline Markdown engine + chunked DOM renderer',
  '  - [x] Independent Viewer/Editor Fluid & Static width controls',
  '- [ ] Phase 3: Build Go `internal/ops`, Wails v3 shell, CodeMirror 6, and CI workflows[^1]',
  '',
  '---',
  '',
  '#### Sample Configuration Query',
  '',
  '```sql',
  'SELECT theme_id, contrast_ratio, updated_at',
  'FROM local_themes',
  'WHERE wcag_aa_verified = TRUE',
  'ORDER BY updated_at DESC;',
  '```',
  '',
  '[^1]: Phase 3 follows the `crueber/AI-Instructions` baseline (`Makefile`, `scripts/check-repo.sh`, Forgejo + GitHub workflows).'
].join('\n');

const DOC_RELEASE = [
  '---',
  'title: "Downright v1.0.0-rc1 Release Notes"',
  'author: "Release Engineering"',
  'status: "Draft (Unsaved Edits)"',
  'updated: "2026-12-16"',
  'tags: [release, checksums, ed25519, packaging]',
  '---',
  '',
  '# Release v1.0.0-rc1 — First Cross-Platform Candidate',
  '',
  'This release candidate packages Downright across **macOS** (`.dmg`), **Windows** (NSIS `.exe` installer), and **Linux** (AppImage, `.deb`, `.rpm`) from a single reproducible Linux CI pipeline.',
  '',
  '> [!IMPORTANT]',
  '> Self-signed macOS and Windows binaries require a one-time OS security confirmation on first launch. Every subsequent in-app update is verified against the embedded Ed25519 key.',
  '',
  '## Highlights',
  '',
  '- Instant cold startup (`~180 ms` warm-cached) and sub-50 ms rendering for 500 KB documents.',
  '- Multi-window + multi-tab editing with **Read**, **Split**, and **Write** modes.',
  '- Toggleable YAML frontmatter, GitHub callouts, offline KaTeX math, and theme-reactive Mermaid diagrams.',
  '- Zero telemetry: no analytics, no crash beacons, remote images blocked by default.',
  '',
  '## Build & Packaging Verification',
  '',
  '```bash',
  '# Reproducible release build from tag via Makefile',
  'make check',
  'make release',
  'cd dist && sha256sum -c SHA256SUMS',
  '```',
  '',
  '## Artifact Matrix',
  '',
  '| Platform | Architecture | Artifact | Signing Method |',
  '| :--- | :--- | :--- | :--- |',
  '| macOS | `arm64` / `amd64` | `Downright-1.0.0-rc1-universal.dmg` | Ad-hoc (`rcodesign`) + Ed25519 |',
  '| Windows | `amd64` | `Downright-1.0.0-rc1-setup.exe` | Self-signed (`osslsigncode`) + Ed25519 |',
  '| Linux | `amd64` / `arm64` | `Downright-1.0.0-rc1.AppImage` | SHA-256 + Ed25519 |',
  '',
  '## Diff Preview: Theme Token Schema',
  '',
  '```diff',
  '  [theme.tokens]',
  '- prose_measure = "72ch"',
  '+ prose_measure = "68ch"',
  '+ callout_border_width = "3px"',
  '  syntax_palette = "unified-aa"',
  '```',
  '',
  '## Upgrade Notes',
  '',
  '1. Verify `SHA256SUMS` if installing manually.',
  '2. User themes placed in `<UserConfigDir>/downright/themes/` hot-reload automatically.',
  '3. Press <kbd>⌘</kbd> + <kbd>,</kbd> to customize Markdown extras and privacy defaults.'
].join('\n');

const DOC_POSTMORTEM = [
  '---',
  'title: "Postmortem: Eliminating Scroll Jitter on 400 KB Docs"',
  'author: "Performance Working Group"',
  'status: "Resolved"',
  'updated: "2026-12-15"',
  'tags: [postmortem, scroll-sync, rendering]',
  '---',
  '',
  '# Incident Postmortem: Split-View Scroll Feedback Loop',
  '',
  'During early prototyping, rapid trackpad flicks on documents exceeding 300 KB caused a 16 ms feedback oscillation between the editor pane and the preview pane.',
  '',
  '## Root Cause',
  '',
  'Programmatic `scrollTop` assignment on the follower pane emitted an asynchronous `scroll` event on the next compositor tick, briefly stealing the leader lock.',
  '',
  '```mermaid',
  'flowchart LR',
  '  User["Trackpad Scroll"] --> Leader["Leader Pane"]',
  '  Leader --> Lock["Acquire 90ms Sync Lock"]',
  '  Lock --> Interp["AST Line Interpolation"]',
  '  Interp --> Follower["Set Follower scrollTop"]',
  '```',
  '',
  '## Quantitative Impact & SLA',
  '',
  'Target frame budget requires $p_{99} \\le 8.33\\text{ ms}$ across $N = 10{,}000$ scroll frames:',
  '',
  '$$\\text{Budget Margin} = 8.33\\text{ ms} - \\mu_{\\text{patch}} - \\sigma_{\\text{sync}}$$',
  '',
  '| Date / Time (UTC) | Event | Measured p99 |',
  '| :--- | :--- | ---: |',
  '| 2026-12-15 14:10 | Unbounded scroll listener oscillation observed | `24.8 ms` |',
  '| 2026-12-15 14:42 | Added timestamped leader lock + `requestAnimationFrame` guard | `4.1 ms` |',
  '| 2026-12-15 15:05 | Added 30-block DOM chunking (`contain: style`) and cached $O(\\log N)$ anchor search | `2.3 ms` |',
  '',
  '## Action Items',
  '',
  '- [x] Enforce unidirectional leader lock with `90 ms` expiry window.',
  '- [x] Anchor sync on `data-line-start` / `data-line-end` block attributes.',
  '- [ ] Add automated 400 KB scroll-latency regression test to `make bench`.'
].join('\n');

export function createInitialFallbackTabs(): TabDocument[] {
  return [
    {
      id: 'tab-arch',
      title: 'ARCHITECTURE.md',
      path: '~/docs/downright/ARCHITECTURE.md',
      dirty: false,
      content: DOC_ARCHITECTURE
    },
    {
      id: 'tab-release',
      title: 'release-notes-v1.0.md',
      path: '~/docs/downright/release-notes-v1.0.md',
      dirty: true,
      content: DOC_RELEASE
    },
    {
      id: 'tab-postmortem',
      title: 'incident-postmortem.md',
      path: '~/docs/downright/incident-postmortem.md',
      dirty: false,
      content: DOC_POSTMORTEM
    }
  ];
}

export function generateStressDoc(): string {
  const parts = [
    '---',
    'title: "400 KB Stress Test Corpus (Chunked Virtual Rendering)"',
    'author: "Downright Benchmark Suite"',
    'status: "Stress Benchmark"',
    'updated: "2026-12-16"',
    'tags: [benchmark, stress-test, virtualization]',
    '---',
    '',
    '# 400 KB Long-Document Stress Benchmark',
    '',
    'This document is synthetically generated at **~420 KB** (~6,000+ lines) to validate instant parsing, 30-block `contain: style` DOM chunking with `overflow-anchor: none`, full-document search, TOC jump accuracy, and smooth scrollbar dragging.',
    '',
    '> [!TIP]',
    '> Open **Find** (`Cmd/Ctrl+F`) and search for `Section 48` or `DiffBlocks` to verify instant navigation across offscreen chunks.',
    ''
  ];

  const sectionCount = 96;
  for (let i = 1; i <= sectionCount; i++) {
    parts.push(`## Section ${i}: Chunked Block Pipeline & Latency Guardrails`);
    parts.push('');
    parts.push(
      `In chunk **#${i}**, Downright groups blocks into 30-block section boundaries with eager layout (\`contain: style\`). ` +
        'When dragging the scrollbar from line 1 to line 6,000, document `scrollHeight` stays invariant (`overflow-anchor: none`) ' +
        'while preserving native browser text selection, copy-paste fidelity, and exact AST line anchors (`data-line-start`). ' +
        'Incremental updates only re-hash modified blocks (`fnv64a`), avoiding full-document DOM thrashing.'
    );
    parts.push('');
    parts.push(
      `Additional verification prose for **Section ${i}**: atomic saves write to a sibling temporary file, flush via \`fsync\`, ` +
        'and atomically rename over the canonical `.md` file on disk while preserving permissions and original `LF`/`CRLF` endings. ' +
        'The security boundary strips unsafe HTML tags and blocks external image URLs unless the operator explicitly opts in.'
    );
    parts.push('');

    if (i % 4 === 0) {
      parts.push('> [!NOTE]');
      parts.push(
        `> Checkpoint #${i}: All \`data-line-start\` anchors remain monotonically ordered with $O(\\log N)$ lookup overhead.`
      );
      parts.push('');
    }

    if (i % 3 === 0) {
      parts.push('```go');
      parts.push(`func VerifyChunk${i}(blocks []Block) bool {`);
      parts.push('    // Ensure deterministic line span and zero layout drift');
      parts.push('    for idx, b := range blocks {');
      parts.push('        if b.EndLine < b.StartLine || idx < 0 {');
      parts.push('            return false');
      parts.push('        }');
      parts.push('    }');
      parts.push('    return true');
      parts.push('}');
      parts.push('```');
      parts.push('');
    }

    if (i % 6 === 0) {
      parts.push('| Checkpoint | Chunk Size | Parse Time | Scroll p99 |');
      parts.push('| :--- | :---: | :---: | ---: |');
      parts.push(`| Batch ${i}-A | 30 blocks | \`0.4 ms\` | \`1.9 ms\` |`);
      parts.push(`| Batch ${i}-B | 30 blocks | \`0.5 ms\` | \`2.1 ms\` |`);
      parts.push(`| Batch ${i}-C | 30 blocks | \`0.4 ms\` | \`1.8 ms\` |`);
      parts.push('');
    }

    parts.push(`- [x] Chunk #${i} parsed and hashed cleanly`);
    parts.push(`- [ ] Stress-scroll verified through section #${i}`);
    parts.push('');
  }

  return parts.join('\n');
}
