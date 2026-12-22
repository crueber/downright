export type ViewMode = 'viewer' | 'split' | 'editor';
export type DocumentKind = 'markdown' | 'plaintext';
export type WidthMode = 'static' | 'fluid';
export type ProseFont = 'serif' | 'sans';
export type RawHtmlMode = 'escaped' | 'sanitized';
export type BuiltinThemeId = 'alabaster' | 'charcoal' | 'sepia' | 'high-contrast';

export interface MarkdownSettings {
  frontmatter: boolean;
  callouts: boolean;
  math: boolean;
  mermaid: boolean;
  rawHtml: RawHtmlMode;
  remoteImages: boolean;
  proseFont: ProseFont;
  viewerWidth: WidthMode;
  viewerMaxWidth: number;
  editorWidth: WidthMode;
  editorMaxWidth: number;
  scrollSync: boolean;
  scrollAcceleration: boolean;
  lineNumbers: boolean;
  lineWrap: boolean;
  fontScale: number;
  autoCheckUpdates: boolean;
  autoSave: boolean;
  theme: string;
}

export interface FolderNode {
  name: string;
  path: string;
  relPath: string;
  isDir: boolean;
  kind?: DocumentKind;
  children?: FolderNode[];
}

export interface FolderTree {
  rootPath: string;
  name: string;
  entries: FolderNode[];
  fileCount: number;
  truncated?: boolean;
}

export interface TocItem {
  id: string;
  level: number;
  text: string;
  lineStart: number;
}

export interface LightboxImage {
  src: string;
  alt: string;
  title: string;
  naturalWidth: number;
  naturalHeight: number;
}

export interface LightboxState {
  images: LightboxImage[];
  index: number;
}

export interface DocStats {
  lines: number;
  words: number;
  bytes: number;
  blocks: number;
  readMinutes: number;
  remoteImagesBlocked: number;
  hasMath: boolean;
  hasMermaid: boolean;
}

export interface BlockItem {
  id: string;
  hash: string;
  startLine: number;
  endLine: number;
  html: string;
}

export interface ChunkItem {
  index: number;
  startLine: number;
  endLine: number;
  html: string;
  blocks?: BlockItem[];
}

export interface BlockPatch {
  op: 'replace' | 'insert' | 'remove' | 'delete';
  index: number;
  block?: BlockItem;
  id?: string;
  hash?: string;
  startLine?: number;
  endLine?: number;
  html?: string;
}

export interface RenderResult {
  html: string;
  chunks: Array<ChunkItem | string>;
  blocks?: BlockItem[];
  patches?: BlockPatch[];
  incremental?: boolean;
  fullReplace?: boolean;
  lineShiftAfter?: number;
  lineShiftDelta?: number;
  toc: TocItem[];
  stats: DocStats;
  parseMs: number;
  version?: number;
}

export interface TabDocument {
  id: string;
  title: string;
  path: string;
  kind?: DocumentKind;
  dirty: boolean;
  content: string;
  externalModified?: boolean;
  lastRender?: RenderResult;
}

export interface SearchMatch {
  index: number;
  line: number;
  col?: number;
}

export interface SearchResult {
  count: number;
  matches: SearchMatch[];
}

export interface ThemeInfo {
  id: string;
  name: string;
  shortName: string;
  badge: string;
  isDark: boolean;
  bg: string;
  accent: string;
  builtin: boolean;
  tokens?: Record<string, string>;
  customCss?: string;
}

export interface FileAssocStatus {
  registered: boolean;
  supported: boolean;
  platform: string;
  extensions: string[];
  message: string;
}

export interface UpdateStatus {
  available: boolean;
  currentVersion: string;
  latestVersion?: string;
  releaseNotes?: string;
  managedInstall?: boolean;
  managedBy?: string;
  verified?: boolean;
  message?: string;
  checkedAt?: string;
  error?: string;
  installing?: boolean;
  simulated?: boolean;
}

export interface SaveResult {
  id: string;
  path: string;
  title: string;
  kind?: DocumentKind;
  dirty: boolean;
  savedAt: string;
}

export interface DropNotice {
  windowName?: string;
  message: string;
  rejected?: string[];
}

export interface DirtyDocSummary {
  id: string;
  title: string;
  path: string;
  isUntitled: boolean;
}

export type CloseConfirmScope = 'tab' | 'window' | 'app' | 'switch' | 'folder';

export interface CloseConfirmRequest {
  scope: CloseConfirmScope;
  windowName?: string;
  dirtyDocs: DirtyDocSummary[];
}

export interface RecentFile {
  path: string;
  title: string;
  openedAt?: string;
}

export interface BootstrapState {
  tabs: TabDocument[];
  activeTabId?: string;
  folder?: FolderTree | null;
  config: MarkdownSettings;
  recentFiles: RecentFile[];
  themes: ThemeInfo[];
  fileAssoc: FileAssocStatus;
  appVersion: string;
  isWails: boolean;
  startupNotice?: string;
}

export type MenuActionType =
  | 'new'
  | 'open'
  | 'open-folder'
  | 'close-folder'
  | 'toggle-folder'
  | 'save'
  | 'save-as'
  | 'close-tab'
  | 'prev-tab'
  | 'next-tab'
  | 'toggle-tabs-menu'
  | 'find'
  | 'toggle-toc'
  | 'toggle-width'
  | 'toggle-focus'
  | 'toggle-shortcuts'
  | 'mode-viewer'
  | 'mode-split'
  | 'mode-editor'
  | 'export-html'
  | 'print'
  | 'settings';
