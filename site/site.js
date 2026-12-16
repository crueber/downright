(() => {
  'use strict';

  // Interactive screenshot tab switcher
  const shotTabs = Array.from(document.querySelectorAll('[role="tab"][data-shot-src]'));
  const heroImg = document.getElementById('hero-shot-img');
  const heroCaption = document.getElementById('hero-shot-caption');

  function activateShotTab(tab) {
    if (!tab || !heroImg) return;
    const src = tab.getAttribute('data-shot-src');
    const alt = tab.getAttribute('data-shot-alt');
    const caption = tab.getAttribute('data-shot-caption');
    if (src) heroImg.setAttribute('src', src);
    if (alt) heroImg.setAttribute('alt', alt);
    if (heroCaption && caption) heroCaption.textContent = caption;

    for (const candidate of shotTabs) {
      const selected = candidate === tab;
      candidate.setAttribute('aria-selected', selected ? 'true' : 'false');
      candidate.tabIndex = selected ? 0 : -1;
    }
  }

  for (let i = 0; i < shotTabs.length; i++) {
    const tab = shotTabs[i];
    tab.addEventListener('click', () => activateShotTab(tab));
    tab.addEventListener('keydown', (ev) => {
      if (ev.key === 'ArrowRight' || ev.key === 'ArrowLeft') {
        ev.preventDefault();
        const dir = ev.key === 'ArrowRight' ? 1 : -1;
        const next = shotTabs[(i + dir + shotTabs.length) % shotTabs.length];
        activateShotTab(next);
        next.focus();
      }
    });
  }

  // Interactive in-memory theme switcher (zero cookies, zero localStorage writes)
  const themeButtons = Array.from(document.querySelectorAll('[data-theme-choice]'));
  for (const btn of themeButtons) {
    btn.addEventListener('click', () => {
      const nextTheme = btn.getAttribute('data-theme-choice');
      if (!nextTheme) return;
      document.documentElement.setAttribute('data-theme', nextTheme);
      for (const candidate of themeButtons) {
        candidate.setAttribute('aria-pressed', candidate === btn ? 'true' : 'false');
      }
    });
  }
})();
