<script lang="ts">
  import type { FolderNode, FolderTree } from '../lib/types';

  interface Props {
    open: boolean;
    tree: FolderTree | null;
    activeFilePath: string;
    activeDirty: boolean;
    width?: number;
    resizing?: boolean;
    onSelectFile: (path: string) => void;
    onRefresh: () => void;
    onCloseFolder: () => void;
  }

  let {
    open,
    tree,
    activeFilePath,
    activeDirty,
    width = 248,
    resizing = false,
    onSelectFile,
    onRefresh,
    onCloseFolder
  }: Props = $props();

  let filterQuery = $state('');
  let collapsedDirs = $state<Set<string>>(new Set());
  let lastRoot = '';

  $effect(() => {
    const root = tree?.rootPath ?? '';
    if (root !== lastRoot) {
      lastRoot = root;
      collapsedDirs = new Set();
      filterQuery = '';
    }
  });

  // Auto-expand ancestor folders containing the currently active file.
  $effect(() => {
    if (!tree || !activeFilePath) return;
    const normRoot = tree.rootPath.replace(/\\/g, '/').replace(/\/+$/, '');
    const normFile = activeFilePath.replace(/\\/g, '/');
    const prefix = `${normRoot}/`;
    if (!normFile.startsWith(prefix)) return;
    const rel = normFile.slice(prefix.length);
    const parts = rel.split('/');
    if (parts.length <= 1) return;
    let changed = false;
    const next = new Set(collapsedDirs);
    for (let i = 1; i < parts.length; i++) {
      const ancestorRel = parts.slice(0, i).join('/');
      if (next.has(ancestorRel)) {
        next.delete(ancestorRel);
        changed = true;
      }
    }
    if (changed) {
      collapsedDirs = next;
    }
  });

  function filterNodes(nodes: FolderNode[], query: string): FolderNode[] {
    if (!query) return nodes;
    const out: FolderNode[] = [];
    for (const node of nodes) {
      if (node.isDir) {
        const filteredChildren = filterNodes(node.children ?? [], query);
        if (filteredChildren.length > 0 || node.name.toLowerCase().includes(query)) {
          out.push({ ...node, children: filteredChildren });
        }
      } else if (
        node.name.toLowerCase().includes(query) ||
        node.relPath.toLowerCase().includes(query)
      ) {
        out.push(node);
      }
    }
    return out;
  }

  const normalizedFilter = $derived(filterQuery.trim().toLowerCase());
  const visibleEntries = $derived.by(() => {
    if (!tree) return [];
    return filterNodes(tree.entries ?? [], normalizedFilter);
  });

  function toggleDir(relPath: string): void {
    const next = new Set(collapsedDirs);
    if (next.has(relPath)) {
      next.delete(relPath);
    } else {
      next.add(relPath);
    }
    collapsedDirs = next;
  }

  function isDirExpanded(relPath: string): boolean {
    if (normalizedFilter.length > 0) return true;
    return !collapsedDirs.has(relPath);
  }
</script>

{#snippet renderNodes(nodes: FolderNode[], depth: number)}
  {#each nodes as node (node.path)}
    {#if node.isDir}
      {@const expanded = isDirExpanded(node.relPath)}
      <div class="folder-branch" role="treeitem" aria-expanded={expanded} aria-selected="false">
        <button
          type="button"
          class="folder-row folder-dir-row"
          style={`padding-left: ${10 + depth * 14}px;`}
          title={node.relPath}
          onclick={() => toggleDir(node.relPath)}
        >
          <svg
            class="folder-chevron"
            class:is-expanded={expanded}
            width="12"
            height="12"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <polyline points="9 6 15 12 9 18" />
          </svg>
          <svg
            class="folder-dir-icon"
            width="13"
            height="13"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M3 7v11a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2h-7l-2-2H5a2 2 0 0 0-2 2z" />
          </svg>
          <span class="folder-node-label">{node.name}</span>
        </button>
        {#if expanded && node.children && node.children.length > 0}
          <div class="folder-children" role="group">
            {@render renderNodes(node.children, depth + 1)}
          </div>
        {/if}
      </div>
    {:else}
      {@const isActive = node.path === activeFilePath}
      <button
        type="button"
        class="folder-row folder-file-row"
        class:is-active={isActive}
        style={`padding-left: ${12 + depth * 14}px;`}
        data-folder-path={node.path}
        data-rel-path={node.relPath}
        role="treeitem"
        aria-selected={isActive}
        aria-current={isActive ? 'page' : undefined}
        title={node.relPath}
        onclick={() => onSelectFile(node.path)}
      >
        {#if isActive && activeDirty}
          <span class="tab-dirty" aria-label="Unsaved changes"></span>
        {/if}
        <span class="folder-node-label">{node.name}</span>
        {#if node.kind === 'plaintext'}
          <span class="folder-kind-badge">TXT</span>
        {/if}
      </button>
    {/if}
  {/each}
{/snippet}

{#if tree}
  <aside
    class="folder-rail"
    class:is-collapsed={!open}
    class:is-resizing={resizing}
    id="folder-rail"
    aria-label="Project folder"
    style={open ? `width: ${width}px; min-width: ${width}px;` : ''}
  >
    <div class="folder-header">
      <div class="folder-title-wrap" title={tree.rootPath}>
        <span class="folder-kicker">Folder</span>
        <span class="folder-name" id="folder-name">{tree.name}</span>
      </div>
      <div class="folder-actions">
        <span class="folder-count" id="folder-file-count">{tree.fileCount}</span>
        <button
          type="button"
          class="folder-icon-btn"
          id="btn-folder-refresh"
          title="Refresh folder"
          aria-label="Refresh folder"
          onclick={onRefresh}
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline points="23 4 23 10 17 10" />
            <path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10" />
          </svg>
        </button>
        <button
          type="button"
          class="folder-icon-btn"
          id="btn-folder-close"
          title="Close folder"
          aria-label="Close folder"
          onclick={onCloseFolder}
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
            <line x1="18" y1="6" x2="6" y2="18" />
            <line x1="6" y1="6" x2="18" y2="18" />
          </svg>
        </button>
      </div>
    </div>

    {#if tree.fileCount > 10}
      <div class="folder-filter-wrap">
        <input
          type="search"
          class="folder-filter-input"
          id="folder-filter-input"
          bind:value={filterQuery}
          placeholder="Filter files…"
          aria-label="Filter files in folder"
        />
      </div>
    {/if}

    <div class="folder-scroll-wrap" role="tree" aria-label={tree.name}>
      {#if tree.fileCount === 0}
        <div class="folder-empty" id="folder-empty-state">
          No Markdown or plain-text files found in this folder.
        </div>
      {:else if visibleEntries.length === 0}
        <div class="folder-empty">No files match “{filterQuery.trim()}”.</div>
      {:else}
        <div class="folder-tree">
          {@render renderNodes(visibleEntries, 0)}
        </div>
      {/if}
      {#if tree.truncated}
        <div class="folder-truncated">Showing first 2,500 entries</div>
      {/if}
    </div>
  </aside>
{/if}
