(function (global) {
  'use strict';

  var DEFAULT_SETTINGS = {
    frontmatter: true,
    callouts: true,
    math: true,
    mermaid: true,
    rawHtml: 'escaped',     // 'escaped' | 'sanitized'
    remoteImages: false,    // false (blocked) | true (allowed - simulated offline SVG)
    scrollSync: true,
    lineNumbers: true,
    lineWrap: true,
    fontScale: 100
  };

  function escapeHtml(str) {
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function slugify(text) {
    return String(text)
      .toLowerCase()
      .replace(/[^\w\s-]/g, '')
      .trim()
      .replace(/\s+/g, '-') || 'section';
  }

  function sanitizeSafeUrl(url) {
    var trimmed = String(url || '').trim();
    if (!trimmed) return '#';
    if (trimmed.charAt(0) === '#') return trimmed;
    var lower = trimmed.toLowerCase();
    if (lower.indexOf('https://') === 0 || lower.indexOf('http://') === 0 || lower.indexOf('mailto:') === 0) {
      return trimmed;
    }
    if (lower.indexOf('data:image/') === 0) return trimmed;
    if (/^[a-z0-9_./-]+$/i.test(trimmed)) return trimmed;
    return '#blocked-unsafe-scheme';
  }

  function isRemoteUrl(url) {
    var lower = String(url || '').trim().toLowerCase();
    return lower.indexOf('http://') === 0 || lower.indexOf('https://') === 0;
  }

  // Lightweight offline code syntax highlighter with token classes
  function highlightCode(code, lang) {
    var l = (lang || '').toLowerCase();
    if (l === 'diff') {
      return code.split('\n').map(function (line) {
        var esc = escapeHtml(line);
        if (line.charAt(0) === '+') return '<span class="tok-add">' + esc + '</span>';
        if (line.charAt(0) === '-') return '<span class="tok-del">' + esc + '</span>';
        if (line.indexOf('@@') === 0) return '<span class="tok-kw">' + esc + '</span>';
        return esc;
      }).join('\n');
    }

    var keywordsMap = {
      go: /\b(package|import|func|type|struct|interface|return|if|else|for|range|var|const|make|len|continue|break|defer|go|select|case|switch|default|true|false|nil)\b/g,
      ts: /\b(export|import|from|interface|type|const|let|var|function|return|if|else|for|of|in|async|await|true|false|null|undefined|boolean|string|number)\b/g,
      js: /\b(export|import|from|const|let|var|function|return|if|else|for|of|in|async|await|true|false|null|undefined)\b/g,
      sql: /\b(SELECT|FROM|WHERE|ORDER|BY|DESC|ASC|AND|OR|NOT|NULL|TRUE|FALSE|JOIN|LEFT|INNER|ON|GROUP|LIMIT|AS|INSERT|INTO|VALUES|UPDATE|SET)\b/gi,
      bash: /\b(cd|make|echo|export|if|then|fi|for|do|done|sha256sum)\b/g
    };

    var lines = code.split('\n');
    return lines.map(function (rawLine) {
      var commentIdx = -1;
      if (l === 'go' || l === 'ts' || l === 'js') {
        commentIdx = rawLine.indexOf('//');
      } else if (l === 'bash' || l === 'yaml' || l === 'sh') {
        var trimmed = rawLine.trim();
        if (trimmed.charAt(0) === '#') commentIdx = rawLine.indexOf('#');
      } else if (l === 'sql') {
        commentIdx = rawLine.indexOf('--');
      }

      var codePart = commentIdx >= 0 ? rawLine.slice(0, commentIdx) : rawLine;
      var commentPart = commentIdx >= 0 ? rawLine.slice(commentIdx) : '';

      var placeholders = [];
      function stash(html) {
        var idx = placeholders.length;
        placeholders.push(html);
        return '\u0000TOK' + idx + '\u0000';
      }

      // Extract strings & backticks first
      codePart = codePart.replace(/("([^"\\]|\\.)*"|'([^'\\]|\\.)*'|`[^`]*`)/g, function (m) {
        return stash('<span class="tok-str">' + escapeHtml(m) + '</span>');
      });

      var esc = escapeHtml(codePart);

      // Numbers
      esc = esc.replace(/\b(\d+(?:\.\d+)?)\b/g, '<span class="tok-num">$1</span>');

      // Keywords
      var kwRegex = keywordsMap[l];
      if (kwRegex) {
        esc = esc.replace(kwRegex, '<span class="tok-kw">$1</span>');
      }

      // Go/TS common types
      if (l === 'go' || l === 'ts') {
        esc = esc.replace(/\b(string|int|int64|uint64|bool|error|Block|BlockPatch|SecurityPosture|time\.Duration)\b/g, '<span class="tok-type">$1</span>');
      }

      // Restore strings
      esc = esc.replace(/\u0000TOK(\d+)\u0000/g, function (_, n) {
        return placeholders[Number(n)];
      });

      if (commentPart) {
        esc += '<span class="tok-cm">' + escapeHtml(commentPart) + '</span>';
      }
      return esc;
    }).join('\n');
  }

  // Render crisp offline typographic math (no CDN)
  function renderTexPretty(tex, isDisplay) {
    var s = escapeHtml(tex.trim());
    s = s.replace(/\\le/g, '&le;')
      .replace(/\\ge/g, '&ge;')
      .replace(/\\ne/g, '&ne;')
      .replace(/\\cdot/g, '&middot;')
      .replace(/\\times/g, '&times;')
      .replace(/\\to/g, '&rarr;')
      .replace(/\\approx/g, '&approx;')
      .replace(/\\mu/g, '&mu;')
      .replace(/\\sigma/g, '&sigma;')
      .replace(/\\alpha/g, '&alpha;')
      .replace(/\\beta/g, '&beta;')
      .replace(/\\log/g, '<span class="dr-math-op">log</span>')
      .replace(/\\text\{([^}]*)\}/g, '<span class="dr-math-text">$1</span>')
      .replace(/\\frac\{([^}]*)\}\{([^}]*)\}/g, '<span class="dr-math-frac"><span class="dr-math-num">$1</span><span class="dr-math-den">$2</span></span>')
      .replace(/_\{([^}]*)\}/g, '<sub>$1</sub>')
      .replace(/\^\{([^}]*)\}/g, '<sup>$1</sup>')
      .replace(/_([a-zA-Z0-9])/g, '<sub>$1</sub>')
      .replace(/\^([a-zA-Z0-9])/g, '<sup>$1</sup>')
      .replace(/\{,\}/g, ',')
      .replace(/[{}]/g, '');
    return isDisplay
      ? '<div class="dr-math-block" role="math" aria-label="' + escapeHtml(tex.trim()) + '">' + s + '</div>'
      : '<span class="dr-math-inline">' + s + '</span>';
  }

  // Theme-reactive inline SVG Mermaid diagram renderer (100% offline)
  function renderMermaidDiagram(source) {
    var lines = source.split('\n').map(function (l) { return l.trim(); }).filter(Boolean);
    var nodes = [];
    var seen = {};
    var edges = [];

    function addNode(id, label) {
      if (!seen[id]) {
        seen[id] = true;
        nodes.push({ id: id, label: label || id });
      } else if (label && label !== id) {
        for (var i = 0; i < nodes.length; i++) {
          if (nodes[i].id === id) nodes[i].label = label;
        }
      }
    }

    function parseEndpoint(raw) {
      var m = raw.match(/^([A-Za-z0-9_]+)\s*(?:\["([^"]+)"\]|\[([^\]]+)\]|\("([^"]+)"\)|\(\(([^)]+)\)\))?/);
      if (!m) return { id: raw.replace(/[^A-Za-z0-9_]/g, '_'), label: raw };
      var label = m[2] || m[3] || m[4] || m[5] || m[1];
      return { id: m[1], label: label };
    }

    for (var i = 0; i < lines.length; i++) {
      var line = lines[i];
      if (/^(flowchart|graph)\s+/i.test(line)) continue;
      var edgeMatch = line.match(/^(.+?)\s*--?>\s*(.+)$/);
      if (edgeMatch) {
        var left = parseEndpoint(edgeMatch[1].trim());
        var right = parseEndpoint(edgeMatch[2].trim());
        addNode(left.id, left.label);
        addNode(right.id, right.label);
        edges.push({ from: left.id, to: right.id });
      }
    }

    if (nodes.length === 0) {
      return '<pre class="dr-code"><code>' + escapeHtml(source) + '</code></pre>';
    }

    // Simple left-to-right layered placement
    var boxW = 148;
    var boxH = 44;
    var gapX = 36;
    var padX = 18;
    var padY = 22;

    // Group into rows of max 4 nodes if many
    var cols = Math.min(nodes.length, 4);
    var rows = Math.ceil(nodes.length / cols);
    var svgW = padX * 2 + cols * boxW + Math.max(0, cols - 1) * gapX;
    var svgH = padY * 2 + rows * boxH + Math.max(0, rows - 1) * 44;

    var pos = {};
    for (var n = 0; n < nodes.length; n++) {
      var r = Math.floor(n / cols);
      var c = n % cols;
      pos[nodes[n].id] = {
        x: padX + c * (boxW + gapX),
        y: padY + r * (boxH + 44)
      };
    }

    var svg = [];
    svg.push('<div class="dr-mermaid-wrap">');
    svg.push('<div class="dr-mermaid-badge">MERMAID · OFFLINE SVG</div>');
    svg.push('<svg class="dr-mermaid-svg" viewBox="0 0 ' + svgW + ' ' + svgH + '" width="' + svgW + '" height="' + svgH + '" role="img" aria-label="Architecture diagram">');
    svg.push('<defs><marker id="dr-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M 0 1 L 10 5 L 0 9 z" fill="var(--dr-accent, #2563eb)"/></marker></defs>');

    for (var e = 0; e < edges.length; e++) {
      var p1 = pos[edges[e].from];
      var p2 = pos[edges[e].to];
      if (!p1 || !p2) continue;
      var x1 = p1.x + boxW;
      var y1 = p1.y + boxH / 2;
      var x2 = p2.x - 2;
      var y2 = p2.y + boxH / 2;
      if (p2.x <= p1.x) {
        // wrap to next row
        x1 = p1.x + boxW / 2;
        y1 = p1.y + boxH;
        x2 = p2.x + boxW / 2;
        y2 = p2.y - 2;
        var midY = (y1 + y2) / 2;
        svg.push('<path d="M ' + x1 + ' ' + y1 + ' C ' + x1 + ' ' + midY + ', ' + x2 + ' ' + midY + ', ' + x2 + ' ' + y2 + '" fill="none" stroke="var(--dr-accent, #2563eb)" stroke-width="1.75" marker-end="url(#dr-arrow)"/>');
      } else {
        var cx = (x1 + x2) / 2;
        svg.push('<path d="M ' + x1 + ' ' + y1 + ' C ' + cx + ' ' + y1 + ', ' + cx + ' ' + y2 + ', ' + x2 + ' ' + y2 + '" fill="none" stroke="var(--dr-accent, #2563eb)" stroke-width="1.75" marker-end="url(#dr-arrow)"/>');
      }
    }

    for (var k = 0; k < nodes.length; k++) {
      var nd = nodes[k];
      var pt = pos[nd.id];
      var text = nd.label.length > 22 ? nd.label.slice(0, 20) + '…' : nd.label;
      svg.push(
        '<g>' +
        '<rect x="' + pt.x + '" y="' + pt.y + '" width="' + boxW + '" height="' + boxH + '" rx="6" ry="6" fill="var(--dr-surface-2, #f3f4f6)" stroke="var(--dr-border, #d1d5db)" stroke-width="1.5"/>' +
        '<text x="' + (pt.x + boxW / 2) + '" y="' + (pt.y + boxH / 2 + 4) + '" text-anchor="middle" font-size="11.5" font-weight="600" fill="var(--dr-text, #111827)" font-family="-apple-system, BlinkMacSystemFont, sans-serif">' + escapeHtml(text) + '</text>' +
        '</g>'
      );
    }

    svg.push('</svg></div>');
    return svg.join('');
  }

  function renderSimulatedRemoteImage(alt, src) {
    return (
      '<figure class="dr-remote-img-allowed">' +
        '<svg viewBox="0 0 640 160" width="100%" height="160" role="img" aria-label="' + escapeHtml(alt || 'Simulated remote image') + '">' +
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
        '<figcaption class="dr-remote-caption">Simulated remote asset (offline prototype) · <code>' + escapeHtml(src) + '</code></figcaption>' +
      '</figure>'
    );
  }

  // Strictly sanitize safe inline/block HTML subset when rawHtml === 'sanitized'
  function sanitizeSafeHtmlTags(escapedLine) {
    // Only unescape strictly allowed safe tags without attributes (except <details open>)
    var out = escapedLine;
    out = out.replace(/&lt;(details|summary|kbd|sub|sup|mark|p|code|br\s*\/?)&gt;/gi, function (_, tag) {
      var clean = tag.toLowerCase().replace(/\s*\/$/, '');
      if (clean === 'br') return '<br>';
      return '<' + clean + '>';
    });
    out = out.replace(/&lt;\/(details|summary|kbd|sub|sup|mark|p|code)&gt;/gi, function (_, tag) {
      return '</' + tag.toLowerCase() + '>';
    });
    return out;
  }

  function renderInline(text, settings, stats, footnotesMap) {
    var placeholders = [];
    function stash(html) {
      var idx = placeholders.length;
      placeholders.push(html);
      return '\u0001INL' + idx + '\u0001';
    }

    var s = String(text || '');

    // 1. Inline code spans
    s = s.replace(/`([^`]+)`/g, function (_, code) {
      return stash('<code class="dr-inline-code">' + escapeHtml(code) + '</code>');
    });

    // 2. Inline math $...$ (single line, non-empty, not $$)
    if (settings.math) {
      s = s.replace(/(?<!\$)\$(?!\$)([^$\n]+?)(?<!\$)\$(?!\$)/g, function (_, tex) {
        stats.hasMath = true;
        return stash(renderTexPretty(tex, false));
      });
    }

    // 3. Images ![alt](src)
    s = s.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, function (_, alt, src) {
      var cleanSrc = src.trim();
      if (isRemoteUrl(cleanSrc)) {
        if (!settings.remoteImages) {
          stats.remoteImagesBlocked += 1;
          return stash(
            '<span class="dr-blocked-img">' +
              '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><line x1="4" y1="4" x2="20" y2="20"/></svg>' +
              '<span><strong>Remote image blocked:</strong> <code>' + escapeHtml(cleanSrc) + '</code> <em>(Enable in Settings)</em></span>' +
            '</span>'
          );
        }
        return stash(renderSimulatedRemoteImage(alt, cleanSrc));
      }
      return stash('<img class="dr-local-img" src="' + escapeHtml(sanitizeSafeUrl(cleanSrc)) + '" alt="' + escapeHtml(alt) + '">');
    });

    // 4. Links [label](url)
    s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, function (_, label, url) {
      var safe = sanitizeSafeUrl(url);
      return stash('<a class="dr-link" href="' + escapeHtml(safe) + '" data-external-url="' + escapeHtml(safe) + '">' + escapeHtml(label) + '</a>');
    });

    // 5. Footnote refs [^1]
    s = s.replace(/\[\^([^\]]+)\]/g, function (_, ref) {
      return stash('<sup class="dr-fn-ref"><a href="#fn-' + escapeHtml(slugify(ref)) + '">[' + escapeHtml(ref) + ']</a></sup>');
    });

    // 6. Escape remaining raw HTML
    s = escapeHtml(s);

    // 7. If rawHtml === 'sanitized', restore strictly safe subset tags
    if (settings.rawHtml === 'sanitized') {
      s = sanitizeSafeHtmlTags(s);
    }

    // 8. Bold, italic, strikethrough
    s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
    s = s.replace(/~~([^~]+)~~/g, '<del>$1</del>');
    s = s.replace(/(^|[\s(])\*([^*\n]+)\*(?=[\s).,!?:;]|$)/g, '$1<em>$2</em>');

    // Restore placeholders
    s = s.replace(/\u0001INL(\d+)\u0001/g, function (_, n) {
      return placeholders[Number(n)];
    });
    return s;
  }

  var CALLOUT_ICONS = {
    note: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>',
    tip: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M9 18h6"/><path d="M10 22h4"/><path d="M12 2a7 7 0 0 0-4 12.7V17h8v-2.3A7 7 0 0 0 12 2z"/></svg>',
    important: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>',
    warning: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>',
    caution: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="7.86 2 16.14 2 22 7.86 22 16.14 16.14 22 7.86 22 2 16.14 2 7.86 7.86 2"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>'
  };

  function parseTableRow(line) {
    var trimmed = line.trim();
    if (trimmed.charAt(0) === '|') trimmed = trimmed.slice(1);
    if (trimmed.charAt(trimmed.length - 1) === '|') trimmed = trimmed.slice(0, -1);
    return trimmed.split('|').map(function (c) { return c.trim(); });
  }

  function isTableSeparator(line) {
    return /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)+\|?\s*$/.test(line);
  }

  function parseTableAlignments(line) {
    return parseTableRow(line).map(function (cell) {
      var left = cell.charAt(0) === ':';
      var right = cell.charAt(cell.length - 1) === ':';
      if (left && right) return 'center';
      if (right) return 'right';
      return 'left';
    });
  }

  function parseAndRender(markdownText, userSettings) {
    var t0 = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
    var settings = Object.assign({}, DEFAULT_SETTINGS, userSettings || {});
    var raw = String(markdownText || '').replace(/\r\n/g, '\n');
    var lines = raw.split('\n');

    var stats = {
      lines: lines.length,
      words: raw.trim() ? raw.trim().split(/\s+/).length : 0,
      bytes: raw.length,
      blocks: 0,
      readMinutes: Math.max(1, Math.round((raw.trim() ? raw.trim().split(/\s+/).length : 0) / 220)),
      remoteImagesBlocked: 0,
      hasMath: false,
      hasMermaid: false
    };

    var toc = [];
    var blocks = []; // { lineStart, lineEnd, html }
    var footnotes = [];
    var slugCounts = {};

    var idx = 0;

    // 1. YAML Frontmatter (preserving exact line offset!)
    if (lines.length > 2 && lines[0].trim() === '---') {
      var fmEnd = -1;
      for (var f = 1; f < Math.min(lines.length, 40); f++) {
        if (lines[f].trim() === '---') {
          fmEnd = f;
          break;
        }
      }
      if (fmEnd > 0) {
        if (settings.frontmatter) {
          var metaRows = [];
          for (var m = 1; m < fmEnd; m++) {
            var kv = lines[m].match(/^([A-Za-z0-9_-]+)\s*:\s*(.*)$/);
            if (kv) {
              var val = kv[2].trim().replace(/^["']|["']$/g, '');
              metaRows.push('<div class="dr-fm-row"><span class="dr-fm-key">' + escapeHtml(kv[1]) + '</span><span class="dr-fm-val">' + escapeHtml(val) + '</span></div>');
            }
          }
          if (metaRows.length > 0) {
            blocks.push({
              lineStart: 1,
              lineEnd: fmEnd + 1,
              html: '<div class="dr-frontmatter" data-line-start="1" data-line-end="' + (fmEnd + 1) + '">' +
                '<div class="dr-fm-header">YAML FRONTMATTER</div>' +
                '<div class="dr-fm-grid">' + metaRows.join('') + '</div></div>'
            });
          }
        }
        idx = fmEnd + 1;
      }
    }

    while (idx < lines.length) {
      var line = lines[idx];
      var trimmed = line.trim();

      if (!trimmed) {
        idx++;
        continue;
      }

      var lineStart = idx + 1;

      // 2. Footnote definition [^id]: text
      var fnMatch = line.match(/^\[\^([^\]]+)\]:\s*(.+)$/);
      if (fnMatch) {
        footnotes.push({ id: fnMatch[1], text: fnMatch[2], line: lineStart });
        idx++;
        continue;
      }

      // 3. Fenced Code / Mermaid blocks ```
      var fenceMatch = line.match(/^```([^\s`]*)\s*$/);
      if (fenceMatch) {
        var lang = (fenceMatch[1] || '').toLowerCase();
        var codeLines = [];
        idx++;
        while (idx < lines.length && !/^```\s*$/.test(lines[idx])) {
          codeLines.push(lines[idx]);
          idx++;
        }
        var lineEnd = Math.min(lines.length, idx + 1);
        if (idx < lines.length) idx++;
        var codeStr = codeLines.join('\n');

        if (lang === 'mermaid') {
          stats.hasMermaid = true;
          if (settings.mermaid) {
            blocks.push({
              lineStart: lineStart,
              lineEnd: lineEnd,
              html: '<div class="dr-block" data-line-start="' + lineStart + '" data-line-end="' + lineEnd + '">' + renderMermaidDiagram(codeStr) + '</div>'
            });
            continue;
          }
        }

        var langBadge = lang ? '<span class="dr-code-lang">' + escapeHtml(lang) + '</span>' : '';
        blocks.push({
          lineStart: lineStart,
          lineEnd: lineEnd,
          html: '<div class="dr-code-wrap" data-line-start="' + lineStart + '" data-line-end="' + lineEnd + '">' +
            (langBadge ? '<div class="dr-code-head">' + langBadge + '</div>' : '') +
            '<pre class="dr-code"><code>' + highlightCode(codeStr, lang) + '</code></pre></div>'
        });
        continue;
      }

      // 4. Display Math $$ ... $$
      if (trimmed.indexOf('$$') === 0) {
        var mathContent = '';
        if (trimmed.length > 4 && trimmed.lastIndexOf('$$') === trimmed.length - 2) {
          mathContent = trimmed.slice(2, -2);
          idx++;
        } else {
          var mLines = [trimmed.slice(2)];
          idx++;
          while (idx < lines.length && lines[idx].trim().indexOf('$$') !== 0) {
            mLines.push(lines[idx]);
            idx++;
          }
          if (idx < lines.length) idx++;
          mathContent = mLines.join('\n');
        }
        var mEnd = idx;
        stats.hasMath = true;
        blocks.push({
          lineStart: lineStart,
          lineEnd: mEnd,
          html: '<div data-line-start="' + lineStart + '" data-line-end="' + mEnd + '">' +
            (settings.math
              ? renderTexPretty(mathContent, true)
              : '<pre class="dr-code"><code>$$' + escapeHtml(mathContent) + '$$</code></pre>') +
            '</div>'
        });
        continue;
      }

      // 5. Headings # ... ######
      var hMatch = line.match(/^(#{1,6})\s+(.+?)\s*#*$/);
      if (hMatch) {
        var level = hMatch[1].length;
        var rawTitle = hMatch[2].trim();
        var baseSlug = slugify(rawTitle);
        var count = slugCounts[baseSlug] || 0;
        slugCounts[baseSlug] = count + 1;
        var hid = count === 0 ? baseSlug : baseSlug + '-' + count;

        toc.push({
          id: hid,
          level: level,
          text: rawTitle.replace(/[*_`~]/g, ''),
          lineStart: lineStart
        });

        blocks.push({
          lineStart: lineStart,
          lineEnd: lineStart,
          html: '<h' + level + ' id="' + escapeHtml(hid) + '" data-line-start="' + lineStart + '" data-line-end="' + lineStart + '">' +
            renderInline(rawTitle, settings, stats) + '</h' + level + '>'
        });
        idx++;
        continue;
      }

      // 6. Horizontal rule
      if (/^(\*\s*\*\s*\*|-{3,}|_{3,})\s*$/.test(trimmed)) {
        blocks.push({
          lineStart: lineStart,
          lineEnd: lineStart,
          html: '<hr data-line-start="' + lineStart + '" data-line-end="' + lineStart + '">'
        });
        idx++;
        continue;
      }

      // 7. Blockquotes & GitHub Callouts
      if (line.charAt(0) === '>') {
        var bqLines = [];
        while (idx < lines.length && (lines[idx].charAt(0) === '>' || (lines[idx].trim() !== '' && bqLines.length > 0 && lines[idx].charAt(0) === '>'))) {
          bqLines.push(lines[idx].replace(/^>\s?/, ''));
          idx++;
        }
        var bqEnd = idx;
        var firstBq = (bqLines[0] || '').trim();
        var calloutMatch = firstBq.match(/^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*(.*)$/i);
        if (calloutMatch && settings.callouts) {
          var cType = calloutMatch[1].toLowerCase();
          var bodyLines = bqLines.slice(1);
          if (calloutMatch[2]) bodyLines.unshift(calloutMatch[2]);
          var bodyHtml = bodyLines.filter(Boolean).map(function (bl) {
            return '<p>' + renderInline(bl, settings, stats) + '</p>';
          }).join('');
          blocks.push({
            lineStart: lineStart,
            lineEnd: bqEnd,
            html: '<div class="dr-callout dr-callout-' + cType + '" data-line-start="' + lineStart + '" data-line-end="' + bqEnd + '">' +
              '<div class="dr-callout-title">' + (CALLOUT_ICONS[cType] || '') + '<span>' + cType.toUpperCase() + '</span></div>' +
              '<div class="dr-callout-body">' + bodyHtml + '</div></div>'
          });
        } else {
          var bHtml = bqLines.filter(Boolean).map(function (bl) {
            return '<p>' + renderInline(bl, settings, stats) + '</p>';
          }).join('');
          blocks.push({
            lineStart: lineStart,
            lineEnd: bqEnd,
            html: '<blockquote data-line-start="' + lineStart + '" data-line-end="' + bqEnd + '">' + bHtml + '</blockquote>'
          });
        }
        continue;
      }

      // 8. GFM Tables
      if (idx + 1 < lines.length && line.indexOf('|') >= 0 && isTableSeparator(lines[idx + 1])) {
        var headers = parseTableRow(line);
        var aligns = parseTableAlignments(lines[idx + 1]);
        idx += 2;
        var rowsHtml = [];
        while (idx < lines.length && lines[idx].trim() !== '' && lines[idx].indexOf('|') >= 0) {
          var cols = parseTableRow(lines[idx]);
          var cells = headers.map(function (_, ci) {
            var al = aligns[ci] || 'left';
            return '<td style="text-align:' + al + '">' + renderInline(cols[ci] || '', settings, stats) + '</td>';
          }).join('');
          rowsHtml.push('<tr>' + cells + '</tr>');
          idx++;
        }
        var tEnd = idx;
        var ths = headers.map(function (h, ci) {
          var al = aligns[ci] || 'left';
          return '<th style="text-align:' + al + '">' + renderInline(h, settings, stats) + '</th>';
        }).join('');
        blocks.push({
          lineStart: lineStart,
          lineEnd: tEnd,
          html: '<div class="dr-table-wrap" data-line-start="' + lineStart + '" data-line-end="' + tEnd + '">' +
            '<table><thead><tr>' + ths + '</tr></thead><tbody>' + rowsHtml.join('') + '</tbody></table></div>'
        });
        continue;
      }

      // 9. Lists (UL, OL, Task lists, 1-level nesting)
      if (/^\s*([-*+]|\d+\.)\s+/.test(line)) {
        var isOrdered = /^\s*\d+\.\s+/.test(line);
        var tag = isOrdered ? 'ol' : 'ul';
        var listItems = [];
        while (idx < lines.length && /^\s*([-*+]|\d+\.)\s+/.test(lines[idx])) {
          var itemLine = lines[idx];
          var indent = itemLine.match(/^(\s*)/)[1].length;
          var itemContent = itemLine.replace(/^\s*(?:[-*+]|\d+\.)\s+/, '');
          var taskMatch = itemContent.match(/^\[([ xX])\]\s+(.*)$/);
          var liClass = indent >= 2 ? ' class="dr-li-nested"' : '';
          if (taskMatch) {
            var checked = taskMatch[1].toLowerCase() === 'x';
            listItems.push(
              '<li class="dr-task-item' + (indent >= 2 ? ' dr-li-nested' : '') + '">' +
              '<input type="checkbox" disabled' + (checked ? ' checked' : '') + ' aria-label="Task status">' +
              '<span>' + renderInline(taskMatch[2], settings, stats) + '</span></li>'
            );
          } else {
            listItems.push('<li' + liClass + '>' + renderInline(itemContent, settings, stats) + '</li>');
          }
          idx++;
        }
        var lEnd = idx;
        blocks.push({
          lineStart: lineStart,
          lineEnd: lEnd,
          html: '<' + tag + ' data-line-start="' + lineStart + '" data-line-end="' + lEnd + '">' + listItems.join('') + '</' + tag + '>'
        });
        continue;
      }

      // 10. Raw HTML block (<details>...</details>) when on its own line
      if (/^\s*<details>/i.test(line)) {
        var pLinesRaw = [line];
        idx++;
        while (idx < lines.length && lines[idx].trim() !== '' && !/^#{1,6}\s/.test(lines[idx])) {
          pLinesRaw.push(lines[idx]);
          idx++;
        }
        var rEnd = idx;
        var combinedRaw = pLinesRaw.join(' ');
        if (settings.rawHtml === 'sanitized') {
          var safeHtml = sanitizeSafeHtmlTags(escapeHtml(combinedRaw));
          blocks.push({
            lineStart: lineStart,
            lineEnd: rEnd,
            html: '<div class="dr-raw-block" data-line-start="' + lineStart + '" data-line-end="' + rEnd + '">' + safeHtml + '</div>'
          });
        } else {
          blocks.push({
            lineStart: lineStart,
            lineEnd: rEnd,
            html: '<div class="dr-escaped-html" data-line-start="' + lineStart + '" data-line-end="' + rEnd + '">' +
              '<span class="dr-escaped-tag">RAW HTML ESCAPED</span>' +
              '<code>' + escapeHtml(combinedRaw) + '</code></div>'
          });
        }
        continue;
      }

      // 11. Paragraph
      var pLines = [line];
      idx++;
      while (
        idx < lines.length &&
        lines[idx].trim() !== '' &&
        !/^(#{1,6}\s|```|>|\$\$|\s*([-*+]|\d+\.)\s+|(\*\s*\*\s*\*|-{3,}|_{3,})\s*$|\[\^[^\]]+\]:)/.test(lines[idx])
      ) {
        if (idx + 1 < lines.length && lines[idx].indexOf('|') >= 0 && isTableSeparator(lines[idx + 1])) break;
        pLines.push(lines[idx]);
        idx++;
      }
      var pEnd = idx;
      blocks.push({
        lineStart: lineStart,
        lineEnd: pEnd,
        html: '<p data-line-start="' + lineStart + '" data-line-end="' + pEnd + '">' + renderInline(pLines.join(' '), settings, stats) + '</p>'
      });
    }

    // Footnotes section
    if (footnotes.length > 0) {
      var fnStart = footnotes[0].line;
      var fnItems = footnotes.map(function (fn) {
        return '<li id="fn-' + escapeHtml(slugify(fn.id)) + '"><strong>[' + escapeHtml(fn.id) + ']</strong> ' + renderInline(fn.text, settings, stats) + '</li>';
      }).join('');
      blocks.push({
        lineStart: fnStart,
        lineEnd: lines.length,
        html: '<aside class="dr-footnotes" data-line-start="' + fnStart + '" data-line-end="' + lines.length + '"><ol>' + fnItems + '</ol></aside>'
      });
    }

    stats.blocks = blocks.length;

    // Group blocks into ~30-block chunks for content-visibility: auto
    var CHUNK_SIZE = 30;
    var chunks = [];
    for (var c = 0; c < blocks.length; c += CHUNK_SIZE) {
      var slice = blocks.slice(c, c + CHUNK_SIZE);
      var cStart = slice[0].lineStart;
      var cEnd = slice[slice.length - 1].lineEnd;
      var inner = slice.map(function (b) { return b.html; }).join('\n');
      chunks.push(
        '<section class="dr-chunk" data-chunk-index="' + (c / CHUNK_SIZE) + '" data-line-start="' + cStart + '" data-line-end="' + cEnd + '">' +
        inner +
        '</section>'
      );
    }

    var t1 = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
    return {
      html: chunks.join('\n'),
      chunks: chunks,
      toc: toc,
      stats: stats,
      parseMs: Math.max(0.1, Math.round((t1 - t0) * 10) / 10)
    };
  }

  function searchMatches(markdownText, query) {
    var q = String(query || '').trim();
    if (!q) return { count: 0, matches: [] };
    var lowerText = String(markdownText || '').toLowerCase();
    var lowerQ = q.toLowerCase();
    var matches = [];
    var pos = 0;
    while (pos <= lowerText.length) {
      var found = lowerText.indexOf(lowerQ, pos);
      if (found === -1) break;
      var before = lowerText.slice(0, found);
      var line = before.split('\n').length;
      matches.push({ index: found, line: line });
      pos = found + lowerQ.length;
      if (matches.length >= 2000) break;
    }
    return { count: matches.length, matches: matches };
  }

  function clearDomHighlights(containerEl) {
    if (!containerEl) return;
    var marks = containerEl.querySelectorAll('mark.dr-find-hit');
    for (var i = 0; i < marks.length; i++) {
      var mark = marks[i];
      var parent = mark.parentNode;
      if (parent) {
        parent.replaceChild(document.createTextNode(mark.textContent || ''), mark);
        parent.normalize();
      }
    }
  }

  function highlightDomMatches(containerEl, query, activeIdx) {
    clearDomHighlights(containerEl);
    var q = String(query || '').trim();
    if (!containerEl || !q) return 0;

    var lowerQ = q.toLowerCase();
    var walker = document.createTreeWalker(containerEl, NodeFilter.SHOW_TEXT, {
      acceptNode: function (node) {
        if (!node.nodeValue || !node.nodeValue.trim()) return NodeFilter.FILTER_REJECT;
        var p = node.parentElement;
        if (!p) return NodeFilter.FILTER_REJECT;
        var tag = p.tagName;
        if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'SVG' || p.closest('svg')) {
          return NodeFilter.FILTER_REJECT;
        }
        return NodeFilter.FILTER_ACCEPT;
      }
    });

    var textNodes = [];
    var cur;
    while ((cur = walker.nextNode())) {
      if (cur.nodeValue.toLowerCase().indexOf(lowerQ) !== -1) {
        textNodes.push(cur);
      }
    }

    var hits = [];
    for (var i = 0; i < textNodes.length; i++) {
      var node = textNodes[i];
      var text = node.nodeValue;
      var lower = text.toLowerCase();
      var frag = document.createDocumentFragment();
      var cursor = 0;
      var idx;
      while ((idx = lower.indexOf(lowerQ, cursor)) !== -1) {
        if (idx > cursor) frag.appendChild(document.createTextNode(text.slice(cursor, idx)));
        var mark = document.createElement('mark');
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
      var safeIdx = ((activeIdx % hits.length) + hits.length) % hits.length;
      var activeEl = hits[safeIdx];
      activeEl.classList.add('dr-find-hit-active');
      if (activeEl.scrollIntoView) {
        activeEl.scrollIntoView({ block: 'center', behavior: 'smooth' });
      }
    }
    return hits.length;
  }

  function exportStandaloneHtml(title, renderedHtml, extraCss) {
    var docTitle = escapeHtml(title || 'Downright Export');
    var full = [
      '<!DOCTYPE html>',
      '<html lang="en">',
      '<head>',
      '<meta charset="utf-8">',
      '<meta name="viewport" content="width=device-width, initial-scale=1">',
      '<title>' + docTitle + '</title>',
      '<style>',
      'body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; max-width: 72ch; margin: 3rem auto; padding: 0 1.5rem; line-height: 1.65; color: #111827; background: #ffffff; }',
      'pre { background: #f3f4f6; padding: 1rem; border-radius: 6px; overflow-x: auto; }',
      'code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.9em; }',
      'table { border-collapse: collapse; width: 100%; margin: 1.25rem 0; }',
      'th, td { border: 1px solid #d1d5db; padding: 0.5rem 0.75rem; }',
      'blockquote { border-left: 3px solid #9ca3af; margin: 1rem 0; padding-left: 1rem; color: #4b5563; }',
      extraCss || '',
      '</style>',
      '</head>',
      '<body>',
      renderedHtml,
      '</body>',
      '</html>'
    ].join('\n');

    try {
      var blob = new Blob([full], { type: 'text/html;charset=utf-8' });
      var url = URL.createObjectURL(blob);
      var a = document.createElement('a');
      a.href = url;
      a.download = (title || 'document').replace(/\.md$/i, '') + '.html';
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
    } catch (_) {
      // Fallback: no-op if blocked in headless test
    }
    return full;
  }

  function bindScrollSync(editorEl, previewEl, getEnabled) {
    if (!editorEl || !previewEl) return function () {};
    var lockOwner = null;
    var lockUntil = 0;

    function now() { return Date.now(); }

    function onEditorScroll() {
      if (!getEnabled()) return;
      var t = now();
      if (lockOwner === 'preview' && t < lockUntil) return;
      lockOwner = 'editor';
      lockUntil = t + 90;

      var edMax = Math.max(1, editorEl.scrollHeight - editorEl.clientHeight);
      var ratio = editorEl.scrollTop / edMax;
      var totalLines = Math.max(1, editorEl.value.split('\n').length);
      var targetLine = Math.round(1 + ratio * (totalLines - 1));

      var anchors = previewEl.querySelectorAll('[data-line-start]');
      if (anchors.length >= 2) {
        var prevA = anchors[0];
        var nextA = anchors[anchors.length - 1];
        for (var i = 0; i < anchors.length; i++) {
          var l = Number(anchors[i].getAttribute('data-line-start'));
          if (l <= targetLine) prevA = anchors[i];
          if (l >= targetLine) { nextA = anchors[i]; break; }
        }
        var l1 = Number(prevA.getAttribute('data-line-start'));
        var l2 = Number(nextA.getAttribute('data-line-start'));
        var y1 = prevA.offsetTop;
        var y2 = nextA.offsetTop;
        var frac = l2 > l1 ? (targetLine - l1) / (l2 - l1) : 0;
        previewEl.scrollTop = Math.max(0, y1 + frac * (y2 - y1) - 24);
      } else {
        var pvMax = Math.max(0, previewEl.scrollHeight - previewEl.clientHeight);
        previewEl.scrollTop = ratio * pvMax;
      }
    }

    function onPreviewScroll() {
      if (!getEnabled()) return;
      var t = now();
      if (lockOwner === 'editor' && t < lockUntil) return;
      lockOwner = 'preview';
      lockUntil = t + 90;

      var pvMax = Math.max(1, previewEl.scrollHeight - previewEl.clientHeight);
      var ratio = previewEl.scrollTop / pvMax;
      var edMax = Math.max(0, editorEl.scrollHeight - editorEl.clientHeight);
      editorEl.scrollTop = ratio * edMax;
    }

    editorEl.addEventListener('scroll', onEditorScroll, { passive: true });
    previewEl.addEventListener('scroll', onPreviewScroll, { passive: true });

    return function unbind() {
      editorEl.removeEventListener('scroll', onEditorScroll);
      previewEl.removeEventListener('scroll', onPreviewScroll);
    };
  }

  global.DownrightEngine = {
    DEFAULT_SETTINGS: DEFAULT_SETTINGS,
    escapeHtml: escapeHtml,
    parseAndRender: parseAndRender,
    searchMatches: searchMatches,
    highlightDomMatches: highlightDomMatches,
    clearDomHighlights: clearDomHighlights,
    exportStandaloneHtml: exportStandaloneHtml,
    bindScrollSync: bindScrollSync
  };
})(window);
