export interface ShortcutEntry {
  label: string;
  keys: string[];
  altKeys?: string[];
  note?: string;
}

export interface ShortcutGroup {
  title: string;
  items: ShortcutEntry[];
}

export function isMacPlatform(): boolean {
  if (typeof navigator === 'undefined') return false;
  const platform = navigator.platform || navigator.userAgent || '';
  return /Mac|iPhone|iPad|iPod/i.test(platform);
}

const MAC_KEY_LABELS: Record<string, string> = {
  Mod: '⌘',
  Shift: '⇧',
  Alt: '⌥',
  Ctrl: '⌃',
  Left: '←',
  Right: '→',
  Esc: 'Esc',
  Tab: 'Tab',
  Home: 'Home'
};

const NON_MAC_KEY_LABELS: Record<string, string> = {
  Mod: 'Ctrl',
  Shift: 'Shift',
  Alt: 'Alt',
  Ctrl: 'Ctrl',
  Left: '←',
  Right: '→',
  Esc: 'Esc',
  Tab: 'Tab',
  Home: 'Home'
};

export function formatShortcutKeys(keys: string[], isMac: boolean): string[] {
  const table = isMac ? MAC_KEY_LABELS : NON_MAC_KEY_LABELS;
  return keys.map((key) => table[key] ?? key);
}

export function formatShortcutCompact(keys: string[], isMac: boolean): string {
  const formatted = formatShortcutKeys(keys, isMac);
  if (!isMac) {
    return formatted.join('+');
  }
  const hasNamedKey = keys.some((k) => k === 'Tab' || k === 'Esc' || k === 'Home');
  return formatted.join(hasNamedKey ? ' ' : '');
}

export const SHORTCUT_GROUPS: ShortcutGroup[] = [
  {
    title: 'Files & Tabs',
    items: [
      { label: 'New Tab', keys: ['Mod', 'N'] },
      { label: 'New Window', keys: ['Mod', 'Shift', 'N'] },
      { label: 'Open File', keys: ['Mod', 'O'] },
      { label: 'Open Folder', keys: ['Mod', 'Alt', 'O'] },
      { label: 'Recent Files', keys: ['Mod', 'Shift', 'O'] },
      { label: 'Save', keys: ['Mod', 'S'] },
      { label: 'Save As', keys: ['Mod', 'Shift', 'S'] },
      { label: 'Print', keys: ['Mod', 'P'] },
      { label: 'Close Tab', keys: ['Mod', 'W'] },
      { label: 'Previous Tab', keys: ['Mod', 'Shift', '['], altKeys: ['Ctrl', 'Shift', 'Tab'] },
      { label: 'Next Tab', keys: ['Mod', 'Shift', ']'], altKeys: ['Ctrl', 'Tab'] }
    ]
  },
  {
    title: 'View & Focus',
    items: [
      { label: 'Focus Mode', keys: ['Mod', 'Shift', 'F'] },
      { label: 'Read Mode', keys: ['Mod', '1'] },
      { label: 'Split Mode', keys: ['Mod', '2'] },
      { label: 'Write Mode', keys: ['Mod', '3'] },
      { label: 'Toggle Folder Sidebar', keys: ['Mod', 'B'] },
      { label: 'Toggle Outline', keys: ['Mod', '\\'] },
      { label: 'Toggle Fluid / Static Width', keys: ['Alt', 'W'] },
      { label: 'Settings', keys: ['Mod', ','] },
      { label: 'Keyboard Shortcuts', keys: ['Mod', '/'] }
    ]
  },
  {
    title: 'Search & Overlays',
    items: [
      { label: 'Find in Document', keys: ['Mod', 'F'] },
      { label: 'Close Overlay / Exit Focus', keys: ['Esc'] },
      { label: 'Lightbox Previous / Next Image', keys: ['Left'], altKeys: ['Right'] }
    ]
  },
  {
    title: 'Editing & Layout',
    items: [
      { label: 'Undo', keys: ['Mod', 'Z'] },
      { label: 'Redo', keys: ['Mod', 'Shift', 'Z'] },
      { label: 'Indent / Outdent', keys: ['Tab'], altKeys: ['Shift', 'Tab'] },
      { label: 'Resize Focused Sash', keys: ['Left'], altKeys: ['Right'] },
      { label: 'Reset Sidebar Width', keys: ['Home'], note: 'when folder or outline sash is focused' }
    ]
  }
];
