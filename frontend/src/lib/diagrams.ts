import mermaid from 'mermaid';

let renderSeq = 0;

function readThemeVar(name: string, fallback: string): string {
  const val = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return val || fallback;
}

function configureMermaid(isDark: boolean): void {
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: 'strict',
    theme: isDark ? 'dark' : 'base',
    fontFamily: readThemeVar('--font-sans', 'system-ui, sans-serif'),
    themeVariables: {
      background: readThemeVar('--dr-surface-elevated', isDark ? '#202025' : '#FFFDF9'),
      primaryColor: readThemeVar('--dr-surface-2', isDark ? '#232328' : '#F1EDE4'),
      primaryTextColor: readThemeVar('--dr-text', isDark ? '#EBEAE4' : '#1C1B18'),
      primaryBorderColor: readThemeVar('--dr-accent', isDark ? '#E07A5F' : '#8C3B2B'),
      lineColor: readThemeVar('--dr-accent', isDark ? '#E07A5F' : '#8C3B2B'),
      secondaryColor: readThemeVar('--dr-surface-2', isDark ? '#232328' : '#F1EDE4'),
      tertiaryColor: readThemeVar('--dr-bg', isDark ? '#18181B' : '#FAF8F4'),
      edgeLabelBackground: readThemeVar('--dr-surface', isDark ? '#18181B' : '#FAF8F4')
    }
  });
}

/**
 * Lazily renders Mermaid diagrams using securityLevel: 'strict'.
 * Preserves the original source in data-mermaid-source so theme switches can
 * cleanly re-render SVGs without re-parsing Markdown.
 */
export async function renderMermaidElements(
  container: HTMLElement,
  isDark: boolean,
  forceRerender = false
): Promise<void> {
  const selector = forceRerender
    ? '.dr-mermaid-pending, .dr-mermaid-rendered'
    : '.dr-mermaid-pending';
  const nodes = Array.from(container.querySelectorAll<HTMLElement>(selector));
  if (nodes.length === 0) return;

  configureMermaid(isDark);

  for (const el of nodes) {
    const source = (el.dataset.mermaid ?? el.dataset.mermaidSource ?? el.textContent ?? '').trim();
    if (!source) continue;
    el.dataset.mermaid = source;

    const id = `dr-mmd-${++renderSeq}`;
    try {
      const { svg, bindFunctions } = await mermaid.render(id, source);
      el.classList.remove('dr-mermaid-pending');
      el.classList.add('dr-mermaid-wrap', 'dr-mermaid-rendered');
      el.innerHTML = `<div class="dr-mermaid-badge">MERMAID · OFFLINE SVG</div>${svg}`;
      const svgEl = el.querySelector('svg');
      if (svgEl) {
        svgEl.classList.add('dr-mermaid-svg');
      }
      if (bindFunctions) {
        bindFunctions(el);
      }
    } catch (err) {
      el.classList.remove('dr-mermaid-pending');
      el.classList.add('dr-mermaid-wrap', 'dr-mermaid-rendered');
      const msg = err instanceof Error ? err.message : 'Invalid Mermaid syntax';
      const errBox = document.createElement('div');
      errBox.className = 'dr-mermaid-error';
      errBox.textContent = `Mermaid diagram error: ${msg}\n\n${source}`;
      el.replaceChildren(errBox);
    }
  }
}
