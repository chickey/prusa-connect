<!--
  Sidebar folder tree for one storage. Loads children on demand and
  auto-expands ancestors of the currently open directory.

  Clicking the chevron expands or collapses a node; clicking the name
  navigates into that folder. Resets when the storage changes.
-->
<script lang="ts">
  import { untrack } from 'svelte';

  import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
  import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';
  import FolderIcon from '@lucide/svelte/icons/folder';
  import FolderOpenIcon from '@lucide/svelte/icons/folder-open';
  import LoaderCircleIcon from '@lucide/svelte/icons/loader-circle';

  import { t } from '../../i18n';

  let {
    storageName,
    rootName,
    directory,
    readFolders,
    onOpen,
  }: {
    /** The storage whose folders are shown. Changing this resets the tree. */
    storageName: string;
    /** Display name used for the root node label. */
    rootName: string;
    /** The currently open directory path. Ancestors are auto-expanded. */
    directory: string;
    /** Fetches the immediate subfolder entries of `path` in `storage`. */
    readFolders: (
      storage: string,
      path: string,
    ) => Promise<ReadonlyArray<{ path: string; name: string }>>;
    /** Called when the reader clicks a folder node. */
    onOpen: (path: string) => void;
  } = $props();

  type NodeData = {
    /** Undefined means not yet loaded; null means loading is in progress. */
    childPaths: readonly string[] | undefined;
    loading: boolean;
    expanded: boolean;
  };

  type VisibleNode = {
    path: string;
    name: string;
    depth: number;
    expanded: boolean;
    loading: boolean;
    /** Undefined before first load — we don't yet know. */
    hasChildren: boolean | undefined;
    isCurrent: boolean;
  };

  // The tree keyed by folder path. Replaced whole on each update so that
  // derived state re-runs (svelte-data.md).
  let nodes = $state.raw(new Map<string, NodeData>());

  // Tracks which storage the current tree belongs to, so a stale async
  // response for the previous storage is silently dropped.
  let activeStorage = $state('');

  const getNode = (path: string): NodeData =>
    nodes.get(path) ?? { childPaths: undefined, loading: false, expanded: false };

  const setNode = (path: string, data: NodeData): void => {
    const next = new Map(nodes);
    next.set(path, data);
    nodes = next;
  };

  const loadChildren = async (storage: string, path: string): Promise<void> => {
    const node = getNode(path);
    if (node.loading || node.childPaths !== undefined) return;

    setNode(path, { ...node, loading: true });
    try {
      const entries = await readFolders(storage, path);
      if (activeStorage !== storage) return;
      setNode(path, {
        childPaths: entries.map((e) => e.path),
        loading: false,
        expanded: true,
      });
    } catch {
      if (activeStorage !== storage) return;
      setNode(path, { childPaths: [], loading: false, expanded: false });
    }
  };

  // Expand all ancestor folders of `dir` and kick off loading for any that
  // haven't been fetched yet. Each level is initiated in parallel — the tree
  // fills in as responses arrive.
  const expandAncestors = (storage: string, dir: string): void => {
    const ancestors: string[] = [''];
    const parts = dir.split('/').filter(Boolean);
    for (let i = 0; i < parts.length; i++) {
      ancestors.push(parts.slice(0, i + 1).join('/'));
    }

    for (const ancestor of ancestors) {
      const node = getNode(ancestor);
      if (node.childPaths === undefined) {
        // Not loaded yet — loadChildren will set expanded:true on completion.
        void loadChildren(storage, ancestor);
      } else if (!node.expanded) {
        setNode(ancestor, { ...node, expanded: true });
      }
    }
  };

  // Reset the tree whenever the storage changes and kick off a root load.
  // loadChildren reads nodes (via getNode) and writes nodes (via setNode).
  // Wrapping in untrack prevents the effect from subscribing to nodes and
  // re-running every time loadChildren sets node.loading = true, which would
  // reset the guard and cause hundreds of concurrent fetches.
  $effect(() => {
    const storage = storageName;
    activeStorage = storage;
    nodes = new Map();
    untrack(() => void loadChildren(storage, ''));
  });

  // When the open directory changes, auto-expand its ancestors.
  // expandAncestors reads and writes nodes; untrack prevents a reactive loop.
  $effect(() => {
    const storage = storageName;
    const dir = directory;
    untrack(() => expandAncestors(storage, dir));
  });

  const toggleNode = async (path: string): Promise<void> => {
    const node = getNode(path);
    if (node.childPaths === undefined) {
      await loadChildren(storageName, path);
    } else {
      setNode(path, { ...node, expanded: !node.expanded });
    }
  };

  // Walk the tree state to produce the flat ordered list of visible nodes.
  const visibleNodes = $derived.by((): VisibleNode[] => {
    const result: VisibleNode[] = [];

    const walk = (path: string, depth: number): void => {
      const node = nodes.get(path);
      const name = depth === 0 ? rootName : path.slice(path.lastIndexOf('/') + 1);
      const expanded = node?.expanded ?? false;

      result.push({
        path,
        name,
        depth,
        expanded,
        loading: node?.loading ?? false,
        hasChildren:
          node?.childPaths === undefined ? undefined : node.childPaths.length > 0,
        isCurrent: directory === path,
      });

      if (expanded && node?.childPaths) {
        for (const childPath of node.childPaths) {
          walk(childPath, depth + 1);
        }
      }
    };

    walk('', 0);
    return result;
  });
</script>

<nav aria-label={t('storage.tree.heading')}>
  {#each visibleNodes as node (node.path)}
    <div
      class="flex min-w-0 items-center"
      style:padding-left="{node.depth * 14}px"
    >
      <!--
        Chevron toggle. Shown for any node whose child count is unknown (not yet
        loaded) or known to be non-zero. A leaf folder (childPaths = []) gets a
        blank spacer instead so names still align.
      -->
      {#if node.hasChildren === false}
        <span class="size-6 shrink-0" aria-hidden="true"></span>
      {:else}
        <button
          type="button"
          class="flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:text-foreground"
          aria-label={node.expanded
            ? t('storage.tree.collapse', { name: node.name })
            : t('storage.tree.expand', { name: node.name })}
          onclick={() => void toggleNode(node.path)}
        >
          {#if node.loading}
            <LoaderCircleIcon class="size-3.5 animate-spin" aria-hidden="true" />
          {:else if node.expanded}
            <ChevronDownIcon class="size-3.5" aria-hidden="true" />
          {:else}
            <ChevronRightIcon class="size-3.5" aria-hidden="true" />
          {/if}
        </button>
      {/if}

      <!-- Folder name — clicking navigates into the folder. -->
      <button
        type="button"
        class={[
          'flex min-w-0 grow items-center gap-1.5 rounded px-1.5 py-1 text-left text-sm',
          node.isCurrent
            ? 'bg-accent font-medium text-accent-foreground'
            : 'text-foreground/80 hover:bg-accent/50',
        ]}
        aria-current={node.isCurrent ? 'page' : undefined}
        onclick={() => onOpen(node.path)}
      >
        {#if node.expanded || node.isCurrent}
          <FolderOpenIcon
            class="size-3.5 shrink-0 text-muted-foreground"
            aria-hidden="true"
          />
        {:else}
          <FolderIcon
            class="size-3.5 shrink-0 text-muted-foreground"
            aria-hidden="true"
          />
        {/if}
        <span class="truncate">{node.name}</span>
      </button>
    </div>
  {/each}
</nav>
