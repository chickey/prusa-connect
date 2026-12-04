import { CORE_STORAGE_KEYS, CORE_STORAGE_PREFIXES } from '@prusa/connect-ui';

import { LOCALE_STORAGE_KEY } from '../i18n';

/** The two storages of the page's origin. A side is null where the browser gives none. */
export interface BrowserStorages {
  readonly local: Storage | null;
  readonly session: Storage | null;
}

// The id of the last person signed in on this browser, so a sign-in as
// somebody else clears what the person before stored.
const LAST_PERSON_KEY = 'pcl.person.last';

/**
 * The `localStorage` keys a person who leaves keeps: the core's own
 * preferences, the language and the note of who was signed in last. Every other key goes,
 * the keys a module wrote itself included.
 */
export const KEPT_LOCAL_KEYS: ReadonlySet<string> = new Set([
  ...CORE_STORAGE_KEYS,
  LOCALE_STORAGE_KEY,
  LAST_PERSON_KEY,
]);

// The address a sign-in through an identity provider carries across the
// round trip. The first page of the person who comes back reads it.
export const RETURN_KEY = 'pcl.signin.return';

// Written after the storages are cleared and read once by the next page, so
// the sign-in can say the session ended. The next document's clear of a left
// person's state keeps it, because the page reads it while it mounts.
const ENDED_KEY = 'pcl.signin.ended';

// Written at every leave, after the clear. A module can still write
// `localStorage` after the clear, from a timer or a `pagehide` handler, so the
// next document clears once more when it finds this note.
const LEFT_KEY = 'pcl.person.left';

/**
 * What the app keeps in `sessionStorage` when a person leaves: the note that
 * the session ended and the address a sign-in through an identity provider
 * carries.
 */
export const KEPT_SESSION_KEYS: ReadonlySet<string> = new Set([
  ENDED_KEY,
  RETURN_KEY,
]);

const reach = <T>(read: () => T): T | null => {
  try {
    return read();
  } catch {
    // A browser set to block site data throws on the read.
    return null;
  }
};

/** The storages of the page, or null for a side the browser blocks. */
export const browserStorages = (): BrowserStorages => ({
  local: reach(() => globalThis.localStorage),
  session: reach(() => globalThis.sessionStorage),
});

const clearExcept = (
  storage: Storage | null,
  kept: ReadonlySet<string>,
  prefixes: readonly string[] = [],
): void => {
  if (storage === null) return;
  try {
    const doomed: string[] = [];
    for (let index = 0; index < storage.length; index += 1) {
      const key = storage.key(index);
      if (
        key !== null &&
        !kept.has(key) &&
        !prefixes.some((prefix) => key.startsWith(prefix))
      ) {
        doomed.push(key);
      }
    }
    for (const key of doomed) storage.removeItem(key);
  } catch {
    // Site data blocked: nothing was kept.
  }
};

/**
 * Removes everything in both storages that is not on the allow-lists above,
 * so what one person's pages or modules stored is not there for the next.
 */
export const forgetBrowserState = (
  storages: BrowserStorages = browserStorages(),
): void => {
  clearExcept(storages.local, KEPT_LOCAL_KEYS, CORE_STORAGE_PREFIXES);
  clearExcept(storages.session, KEPT_SESSION_KEYS);
};

/** The part of `indexedDB` the clearing uses. */
export interface DatabaseFactory {
  /** Missing in some browsers, where the databases cannot be listed. */
  databases?: () => Promise<readonly { name?: string | undefined }[]>;
  deleteDatabase: (name: string) => {
    onsuccess: unknown;
    onerror: unknown;
    onblocked: unknown;
  };
}

/** The origin's stores other than the two storages. */
export interface OriginData {
  readonly indexedDB?: DatabaseFactory | undefined;
  readonly caches?: Pick<CacheStorage, 'keys' | 'delete'> | undefined;
  readonly serviceWorker?:
    | {
        getRegistrations: () => Promise<
          readonly { unregister: () => Promise<boolean> }[]
        >;
      }
    | undefined;
}

/** The longest the page waits for the origin's stores before it loads the new page. */
export const ORIGIN_CLEAR_TIMEOUT_MS = 2000;

/** The origin's stores of the page. A side is undefined where the browser gives none. */
export const browserOriginData = (): OriginData => ({
  indexedDB: reach(() => globalThis.indexedDB) ?? undefined,
  caches: reach(() => globalThis.caches) ?? undefined,
  serviceWorker: reach(() => globalThis.navigator.serviceWorker) ?? undefined,
});

// Runs one step. A step that throws or rejects is dropped: the clearing is
// best effort and never stops a sign-out.
const attempt = async (step: () => Promise<unknown>): Promise<void> => {
  try {
    await step();
  } catch {
    // The API is blocked or refused: there is nothing more to do here.
  }
};

const deleteDatabases = async (factory: DatabaseFactory): Promise<void> => {
  // `databases()` is missing in some browsers. They keep their databases,
  // because a name that is not known cannot be deleted.
  if (factory.databases === undefined) return;
  const listed = await factory.databases();
  await Promise.all(
    listed.map((database) =>
      attempt(
        () =>
          new Promise<void>((resolve) => {
            if (database.name === undefined) {
              resolve();

              return;
            }
            const request = factory.deleteDatabase(database.name);
            // A blocked delete finishes when the old page unloads.
            request.onsuccess = () => {
              resolve();
            };
            request.onerror = () => {
              resolve();
            };
            request.onblocked = () => {
              resolve();
            };
          }),
      ),
    ),
  );
};

/**
 * Deletes every IndexedDB database, every Cache API cache and every service
 * worker registration of this origin, so what one person's modules kept there
 * is not there for the next person, and a worker a module registered does not
 * outlive the page. Each step is guarded, and the wait is bounded by
 * `timeoutMs`, so a promise that never settles cannot stop the new page from
 * loading.
 */
export const forgetOriginData = async (
  data: OriginData = browserOriginData(),
  timeoutMs: number = ORIGIN_CLEAR_TIMEOUT_MS,
): Promise<void> => {
  const { indexedDB, caches, serviceWorker } = data;
  const steps: Promise<void>[] = [];
  if (indexedDB !== undefined) {
    steps.push(attempt(() => deleteDatabases(indexedDB)));
  }
  if (caches !== undefined) {
    steps.push(
      attempt(async () => {
        const names = await caches.keys();
        await Promise.all(
          names.map((name) => attempt(() => caches.delete(name))),
        );
      }),
    );
  }
  if (serviceWorker !== undefined) {
    steps.push(
      attempt(async () => {
        const held = await serviceWorker.getRegistrations();
        await Promise.all(held.map((one) => attempt(() => one.unregister())));
      }),
    );
  }

  let timer: ReturnType<typeof setTimeout> | undefined;
  const expired = new Promise<void>((resolve) => {
    timer = setTimeout(resolve, timeoutMs);
  });
  await Promise.race([Promise.all(steps), expired]);
  clearTimeout(timer);
};

/** Leaves a note for the next page that the session ended under the person. */
export const markSessionEnded = (
  storages: BrowserStorages = browserStorages(),
): void => {
  try {
    storages.session?.setItem(ENDED_KEY, '1');
  } catch {
    // The sign-in then draws without the note.
  }
};

/** True once after {@link markSessionEnded}: the note is read and removed. */
export const takeSessionEndedMark = (
  storages: BrowserStorages = browserStorages(),
): boolean => {
  try {
    const marked = storages.session?.getItem(ENDED_KEY) === '1';
    storages.session?.removeItem(ENDED_KEY);

    return marked;
  } catch {
    return false;
  }
};

/** Leaves a note for the next document that a person left this one. */
export const markPersonLeft = (
  storages: BrowserStorages = browserStorages(),
): void => {
  try {
    storages.session?.setItem(LEFT_KEY, '1');
  } catch {
    // The next document then does not clear a second time.
  }
};

/**
 * Clears the browser state once more when the document before this one was
 * left by a person, so a key a module wrote after the first clear is gone
 * before anything runs. The note is read and removed.
 */
export const forgetStateOfLeftPerson = (
  storages: BrowserStorages = browserStorages(),
): void => {
  try {
    if (storages.session?.getItem(LEFT_KEY) !== '1') return;
    storages.session.removeItem(LEFT_KEY);
  } catch {
    return;
  }
  forgetBrowserState(storages);
};

/**
 * The id of the person signed in last on this browser, or null when none is
 * recorded or the storage is blocked.
 */
export const lastPerson = (
  storages: BrowserStorages = browserStorages(),
): string | null => {
  try {
    return storages.local?.getItem(LAST_PERSON_KEY) ?? null;
  } catch {
    return null;
  }
};

/** Records `id` as the person signed in last on this browser. */
export const rememberPerson = (
  id: string,
  storages: BrowserStorages = browserStorages(),
): void => {
  try {
    storages.local?.setItem(LAST_PERSON_KEY, id);
  } catch {
    // The next document then clears again.
  }
};

/**
 * Clears what an earlier person left in this document's origin, without a new
 * document, and records `id` as the person who is signed in. It is for the
 * first person of a document, in which no module bundle has run yet. The
 * clearing comes first, so a storage that refuses the record still clears.
 */
export const forgetEarlierPerson = (
  id: string,
  storages?: BrowserStorages,
  origin?: OriginData,
): Promise<void> => {
  forgetBrowserState(storages);
  rememberPerson(id, storages);

  return forgetOriginData(origin);
};

/** How a page ends for a person who leaves, and where the next one starts. */
export interface NewPage {
  /** True when the core ended the session, not the person. */
  readonly refused?: boolean;
  /** Loads a new document at the address. Nothing the old page ran survives it. */
  readonly load: (address: string) => void;
  readonly address: string;
  readonly storages?: BrowserStorages | undefined;
  readonly origin?: OriginData | undefined;
}

/**
 * Clears the browser state, then loads a new document once the origin's
 * databases, caches and service workers are deleted, or a short wait ends.
 */
export const loadNewPage = ({
  refused = false,
  load,
  address,
  storages,
  origin,
}: NewPage): Promise<void> => {
  forgetBrowserState(storages);
  markPersonLeft(storages);
  if (refused) markSessionEnded(storages);

  return forgetOriginData(origin).then(() => {
    load(address);
  });
};
