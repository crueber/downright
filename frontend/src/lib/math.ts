import katex from 'katex';
import 'katex/dist/katex.min.css';

/**
 * Lazily typesets all .dr-math-inline and .dr-math-block elements inside container.
 * Strictly disables untrusted links/HTML via trust: false.
 */
export function renderMathElements(container: HTMLElement): void {
  const nodes = container.querySelectorAll<HTMLElement>('.dr-math-inline, .dr-math-block');
  for (const el of nodes) {
    const tex = (el.dataset.tex ?? el.textContent ?? '').trim();
    if (!tex) continue;
    if (el.dataset.katexRendered === tex) continue;

    const displayMode = el.classList.contains('dr-math-block');
    el.dataset.tex = tex;
    try {
      katex.render(tex, el, {
        displayMode,
        throwOnError: false,
        strict: 'ignore',
        output: 'htmlAndMathml',
        trust: false
      });
      el.dataset.katexRendered = tex;
    } catch (err) {
      el.classList.add('dr-math-error');
      el.textContent = err instanceof Error ? `${tex} (${err.message})` : tex;
      el.dataset.katexRendered = tex;
    }
  }
}
