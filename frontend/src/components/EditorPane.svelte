<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { Annotation, Compartment, EditorState, type Extension } from '@codemirror/state';
  import {
    EditorView,
    drawSelection,
    highlightActiveLine,
    highlightActiveLineGutter,
    keymap,
    lineNumbers as cmLineNumbers
  } from '@codemirror/view';
  import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
  import { markdown, markdownLanguage } from '@codemirror/lang-markdown';
  import { HighlightStyle, syntaxHighlighting } from '@codemirror/language';
  import { tags } from '@lezer/highlight';
  import { decideEditorFlush } from '../lib/editorScheduling';
  import { attachAcceleratedWheel, type AcceleratedWheelHandle } from '../lib/scrollAcceleration';
  import type { DocumentKind } from '../lib/types';

  interface Props {
    tabId: string;
    content: string;
    kind?: DocumentKind;
    lineNumbers: boolean;
    lineWrap: boolean;
    scrollAcceleration?: boolean;
    flexStyle?: string;
    onChange: (nextContent: string, cursorLine: number) => void;
    onScroll?: (info: {
      scrollTop: number;
      maxScroll: number;
      topLine: number;
      topLineFloat: number;
      totalLines: number;
    }) => void;
  }

  let {
    tabId,
    content,
    kind = 'markdown',
    lineNumbers,
    lineWrap,
    scrollAcceleration = true,
    flexStyle = '',
    onChange,
    onScroll
  }: Props = $props();

  let hostEl: HTMLDivElement | undefined = $state();
  let view: EditorView | undefined;

  const programmaticSync = Annotation.define<boolean>();
  const lineNumbersComp = new Compartment();
  const lineWrapComp = new Compartment();
  const languageComp = new Compartment();
  const tabStates = new Map<string, EditorState>();
  const editorDefaultKeymap = defaultKeymap.filter((binding) => binding.key !== 'Mod-/');

  let currentTabId = '';
  let lastDispatchedContent = '';
  let changeTimer: ReturnType<typeof setTimeout> | undefined;
  let firstPendingAt = 0;
  let pendingText = '';
  let pendingCursorLine = 1;
  let scrollRafId: number | null = null;
  let isPointerInteracting = false;
  let suppressScrollUntilRaf = 0;
  let wheelHandle: AcceleratedWheelHandle | null = null;

  function flushPendingChange(): void {
    if (changeTimer) {
      clearTimeout(changeTimer);
      changeTimer = undefined;
    }
    if (!firstPendingAt) return;
    firstPendingAt = 0;
    onChange(pendingText, pendingCursorLine);
  }

  function clearPendingChange(): void {
    if (changeTimer) {
      clearTimeout(changeTimer);
      changeTimer = undefined;
    }
    firstPendingAt = 0;
  }

  const editorialHighlight = HighlightStyle.define([
    { tag: tags.heading, color: 'var(--tok-kw)', fontWeight: '700' },
    { tag: [tags.heading1, tags.heading2, tags.heading3], color: 'var(--tok-kw)', fontWeight: '700' },
    { tag: [tags.keyword, tags.operatorKeyword, tags.controlKeyword, tags.definitionKeyword], color: 'var(--tok-kw)', fontWeight: '600' },
    { tag: [tags.string, tags.docString, tags.character, tags.attributeValue], color: 'var(--tok-str)' },
    { tag: [tags.number, tags.integer, tags.float, tags.bool, tags.atom], color: 'var(--tok-num)' },
    { tag: [tags.comment, tags.lineComment, tags.blockComment, tags.docComment, tags.quote], color: 'var(--tok-cm)', fontStyle: 'italic' },
    { tag: [tags.typeName, tags.className, tags.tagName, tags.propertyName, tags.attributeName, tags.link, tags.url], color: 'var(--tok-type)' },
    { tag: tags.strong, fontWeight: '700' },
    { tag: tags.emphasis, fontStyle: 'italic' },
    { tag: tags.strikethrough, textDecoration: 'line-through', color: 'var(--dr-muted)' },
    { tag: tags.monospace, color: 'var(--tok-str)' },
    { tag: tags.inserted, color: 'var(--tok-add)' },
    { tag: tags.deleted, color: 'var(--tok-del)' },
    { tag: [tags.meta, tags.processingInstruction, tags.contentSeparator], color: 'var(--dr-muted)' }
  ]);

  function languageExtensions(docKind: DocumentKind): Extension {
    if (docKind === 'plaintext') {
      return [];
    }
    return [markdown({ base: markdownLanguage }), syntaxHighlighting(editorialHighlight)];
  }

  function buildExtensions(): Extension[] {
    return [
      lineNumbersComp.of(lineNumbers ? cmLineNumbers() : []),
      lineWrapComp.of(lineWrap ? EditorView.lineWrapping : []),
      languageComp.of(languageExtensions(kind)),
      history(),
      drawSelection(),
      highlightActiveLine(),
      highlightActiveLineGutter(),
      keymap.of([indentWithTab, ...editorDefaultKeymap, ...historyKeymap]),
      EditorView.updateListener.of((update) => {
        if (!update.docChanged) return;
        const hasUserEdit = update.transactions.some(
          (tr) => tr.docChanged && tr.annotation(programmaticSync) !== true
        );
        if (!hasUserEdit) return;
        const nextText = update.state.doc.toString();
        const cursorLine = update.state.doc.lineAt(update.state.selection.main.head).number;
        lastDispatchedContent = nextText;
        pendingText = nextText;
        pendingCursorLine = cursorLine;

        const now = Date.now();
        if (!firstPendingAt) {
          firstPendingAt = now;
        }
        const decision = decideEditorFlush(now, firstPendingAt, nextText.length);
        if (decision.flushImmediately) {
          flushPendingChange();
          return;
        }
        if (changeTimer) clearTimeout(changeTimer);
        changeTimer = setTimeout(flushPendingChange, decision.delayMs);
      })
    ];
  }

  function createState(docText: string): EditorState {
    return EditorState.create({
      doc: docText,
      extensions: buildExtensions()
    });
  }

  $effect(() => {
    void scrollAcceleration;
    wheelHandle?.reset();
  });

  function handlePointerDown(): void {
    isPointerInteracting = true;
    wheelHandle?.reset();
  }

  function handleWindowPointerEnd(): void {
    isPointerInteracting = false;
  }

  function computeTopLineFloat(v: EditorView, scrollTop: number): { topLine: number; topLineFloat: number } {
    const block = v.lineBlockAtHeight(scrollTop);
    const topLine = v.state.doc.lineAt(block.from).number;
    const frac = Math.max(0, Math.min(0.999, (scrollTop - block.top) / Math.max(1, block.height)));
    return { topLine, topLineFloat: topLine + frac };
  }

  function handleDomScroll() {
    if (suppressScrollUntilRaf > 0) return;
    if (!view || !onScroll) return;
    if (scrollRafId !== null) return;
    scrollRafId = requestAnimationFrame(() => {
      scrollRafId = null;
      if (!view || !onScroll) return;
      const scroller = view.scrollDOM;
      const maxScroll = Math.max(0, scroller.scrollHeight - scroller.clientHeight);
      const { topLine, topLineFloat } = computeTopLineFloat(view, scroller.scrollTop);
      onScroll({
        scrollTop: scroller.scrollTop,
        maxScroll,
        topLine,
        topLineFloat,
        totalLines: view.state.doc.lines
      });
    });
  }

  onMount(() => {
    if (!hostEl) return;
    currentTabId = tabId;
    lastDispatchedContent = content;
    const initialState = createState(content);
    tabStates.set(tabId, initialState);

    view = new EditorView({
      state: initialState,
      parent: hostEl
    });

    view.scrollDOM.addEventListener('pointerdown', handlePointerDown);
    view.scrollDOM.addEventListener('scroll', handleDomScroll, { passive: true });
    wheelHandle = attachAcceleratedWheel(view.scrollDOM, {
      isEnabled: () => scrollAcceleration,
      isPointerInteracting: () => isPointerInteracting
    });
    window.addEventListener('pointerup', handleWindowPointerEnd);
    window.addEventListener('pointercancel', handleWindowPointerEnd);
  });

  onDestroy(() => {
    wheelHandle?.destroy();
    wheelHandle = null;
    clearPendingChange();
    if (scrollRafId !== null) {
      cancelAnimationFrame(scrollRafId);
      scrollRafId = null;
    }
    window.removeEventListener('pointerup', handleWindowPointerEnd);
    window.removeEventListener('pointercancel', handleWindowPointerEnd);
    if (view) {
      view.scrollDOM.removeEventListener('pointerdown', handlePointerDown);
      view.scrollDOM.removeEventListener('scroll', handleDomScroll);
      view.destroy();
      view = undefined;
    }
    tabStates.clear();
  });

  export function resetScrollTop(): void {
    wheelHandle?.reset();
    if (scrollRafId !== null) {
      cancelAnimationFrame(scrollRafId);
      scrollRafId = null;
    }
    if (!view) return;
    suppressScrollUntilRaf++;
    view.scrollDOM.scrollTop = 0;
    requestAnimationFrame(() => {
      if (view) {
        view.scrollDOM.scrollTop = 0;
      }
      requestAnimationFrame(() => {
        suppressScrollUntilRaf = Math.max(0, suppressScrollUntilRaf - 1);
      });
    });
  }

  // React to tab switch or external reload
  $effect(() => {
    const nextTabId = tabId;
    const nextContent = content;
    if (!view) return;

    if (nextTabId !== currentTabId) {
      wheelHandle?.reset();
      clearPendingChange();
      if (scrollRafId !== null) {
        cancelAnimationFrame(scrollRafId);
        scrollRafId = null;
      }
      suppressScrollUntilRaf++;
      view.scrollDOM.scrollTop = 0;

      if (currentTabId) {
        tabStates.set(currentTabId, view.state);
      }
      currentTabId = nextTabId;
      const saved = tabStates.get(nextTabId);
      let isFreshState = false;
      if (saved && saved.doc.toString() === nextContent) {
        view.setState(saved);
      } else {
        const fresh = createState(nextContent);
        tabStates.set(nextTabId, fresh);
        view.setState(fresh);
        isFreshState = true;
      }
      // Ensure dynamic compartments match current settings
      view.dispatch({
        selection: isFreshState ? { anchor: 0 } : undefined,
        effects: [
          lineNumbersComp.reconfigure(lineNumbers ? cmLineNumbers() : []),
          lineWrapComp.reconfigure(lineWrap ? EditorView.lineWrapping : []),
          languageComp.reconfigure(languageExtensions(kind)),
          ...(isFreshState ? [EditorView.scrollIntoView(0, { y: 'start' })] : [])
        ]
      });
      lastDispatchedContent = nextContent;
      view.scrollDOM.scrollTop = 0;
      requestAnimationFrame(() => {
        if (view) {
          view.scrollDOM.scrollTop = 0;
        }
        requestAnimationFrame(() => {
          suppressScrollUntilRaf = Math.max(0, suppressScrollUntilRaf - 1);
        });
      });
      return;
    }

    if (nextContent !== lastDispatchedContent && nextContent !== view.state.doc.toString()) {
      lastDispatchedContent = nextContent;
      view.dispatch({
        changes: { from: 0, to: view.state.doc.length, insert: nextContent },
        annotations: programmaticSync.of(true)
      });
    }
  });

  // React to live lineNumbers / lineWrap / document kind changes
  $effect(() => {
    const showNumbers = lineNumbers;
    const wrap = lineWrap;
    const docKind = kind;
    if (!view) return;
    view.dispatch({
      effects: [
        lineNumbersComp.reconfigure(showNumbers ? cmLineNumbers() : []),
        lineWrapComp.reconfigure(wrap ? EditorView.lineWrapping : []),
        languageComp.reconfigure(languageExtensions(docKind))
      ]
    });
  });

  export function scrollToLine(lineNumber: number, focusCaret = false): void {
    if (!view) return;
    wheelHandle?.cancelGlide();
    const doc = view.state.doc;
    const clamped = Math.max(1, Math.min(doc.lines, lineNumber));
    const line = doc.line(clamped);
    view.dispatch({
      selection: focusCaret ? { anchor: line.from } : undefined,
      effects: EditorView.scrollIntoView(line.from, { y: 'start', yMargin: 24 })
    });
    if (focusCaret) view.focus();
  }

  export function selectRange(from: number, to: number): void {
    if (!view) return;
    wheelHandle?.cancelGlide();
    const max = view.state.doc.length;
    const safeFrom = Math.max(0, Math.min(max, from));
    const safeTo = Math.max(safeFrom, Math.min(max, to));
    view.dispatch({
      selection: { anchor: safeFrom, head: safeTo },
      effects: EditorView.scrollIntoView(safeFrom, { y: 'center' })
    });
  }

  export function scrollToRatio(ratio: number): void {
    if (!view || isPointerInteracting) return;
    wheelHandle?.cancelGlide();
    const scroller = view.scrollDOM;
    const maxScroll = Math.max(0, scroller.scrollHeight - scroller.clientHeight);
    const clamped = Math.max(0, Math.min(maxScroll, ratio * maxScroll));
    if (Math.abs(scroller.scrollTop - clamped) < 0.5) return;
    suppressScrollUntilRaf++;
    scroller.scrollTop = clamped;
    requestAnimationFrame(() => {
      suppressScrollUntilRaf = Math.max(0, suppressScrollUntilRaf - 1);
    });
  }

  export function scrollToLineTop(lineNumber: number): void {
    if (!view || isPointerInteracting) return;
    wheelHandle?.cancelGlide();
    const doc = view.state.doc;
    const clamped = Math.max(1, Math.min(doc.lines, Math.floor(lineNumber)));
    const line = doc.line(clamped);
    const block = view.lineBlockAt(line.from);
    const scroller = view.scrollDOM;
    const maxScroll = Math.max(0, scroller.scrollHeight - scroller.clientHeight);
    const clampedTop = Math.max(0, Math.min(maxScroll, block.top));
    if (Math.abs(scroller.scrollTop - clampedTop) < 0.5) return;
    suppressScrollUntilRaf++;
    scroller.scrollTop = clampedTop;
    requestAnimationFrame(() => {
      suppressScrollUntilRaf = Math.max(0, suppressScrollUntilRaf - 1);
    });
  }

  export function getCursorViewportRatio(): number {
    if (!view) return 0.35;
    const coords = view.coordsAtPos(view.state.selection.main.head);
    if (!coords) return 0.35;
    const scrollerRect = view.scrollDOM.getBoundingClientRect();
    if (scrollerRect.height <= 0) return 0.35;
    const ratio = (coords.top - scrollerRect.top) / scrollerRect.height;
    return Math.max(0.15, Math.min(0.80, ratio));
  }

  export function requestMeasure(): void {
    view?.requestMeasure();
  }

  export function getScrollInfo(): {
    scrollTop: number;
    maxScroll: number;
    topLine: number;
    topLineFloat: number;
    totalLines: number;
  } {
    if (!view) {
      return { scrollTop: 0, maxScroll: 0, topLine: 1, topLineFloat: 1, totalLines: 1 };
    }
    const scroller = view.scrollDOM;
    const maxScroll = Math.max(0, scroller.scrollHeight - scroller.clientHeight);
    const { topLine, topLineFloat } = computeTopLineFloat(view, scroller.scrollTop);
    return {
      scrollTop: scroller.scrollTop,
      maxScroll,
      topLine,
      topLineFloat,
      totalLines: view.state.doc.lines
    };
  }

  export function focus(): void {
    view?.focus();
  }

  export function dropTabState(id: string): void {
    tabStates.delete(id);
  }

  export function flushPending(): void {
    flushPendingChange();
  }
</script>

<section class="editor-pane" id="editor-pane" aria-label="Markdown editor" style={flexStyle}>
  <div class="editor-inner">
    <div bind:this={hostEl} class="cm-host" aria-label="Markdown source"></div>
  </div>
</section>
