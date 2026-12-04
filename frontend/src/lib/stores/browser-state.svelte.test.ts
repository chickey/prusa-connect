import { afterEach, describe, expect, it, vi } from 'vitest';

import { CORE_STORAGE_KEYS, CORE_STORAGE_PREFIXES } from '@prusa/connect-ui';

import {
  browserOriginData,
  forgetBrowserState,
  forgetStateOfLeftPerson,
  markPersonLeft,
  forgetOriginData,
  type OriginData,
  markSessionEnded,
  forgetEarlierPerson,
  lastPerson,
  rememberPerson,
  takeSessionEndedMark,
} from './browser-state';

const storages = { local: localStorage, session: sessionStorage };

afterEach(() => {
  localStorage.clear();
  sessionStorage.clear();
});

describe('the note that a session ended', () => {
  it('survives the clearing that comes before it and is read once', () => {
    localStorage.setItem('prusa-connect.locale', 'cs');
    forgetBrowserState(storages);
    markSessionEnded(storages);

    expect(takeSessionEndedMark(storages)).toBe(true);
    expect(takeSessionEndedMark(storages)).toBe(false);
  });

  it('is false when none was left', () => {
    expect(takeSessionEndedMark(storages)).toBe(false);
  });
});

describe('the clearing that the document after a leave runs', () => {
  it('removes a key written after the first clear and keeps the note that the session ended', () => {
    forgetBrowserState(storages);
    markPersonLeft(storages);
    markSessionEnded(storages);
    localStorage.setItem('com.example.late-timer', 'x');
    sessionStorage.setItem('com.example.late-pagehide', 'x');

    forgetStateOfLeftPerson(storages);

    expect(Object.keys(localStorage)).toEqual([]);
    expect(Object.keys(sessionStorage)).toEqual(['pcl.signin.ended']);
    expect(takeSessionEndedMark(storages)).toBe(true);
  });

  it('runs once for a leave', () => {
    markPersonLeft(storages);
    forgetStateOfLeftPerson(storages);
    localStorage.setItem('com.example.draft', 'x');

    forgetStateOfLeftPerson(storages);

    expect(Object.keys(localStorage)).toEqual(['com.example.draft']);
  });

  it('clears nothing when no person left', () => {
    localStorage.setItem('com.example.draft', 'x');

    forgetStateOfLeftPerson(storages);

    expect(Object.keys(localStorage)).toEqual(['com.example.draft']);
  });
});

describe('forgetting the browser state', () => {
  it('keeps what the core writes for its own preferences and drops the rest', () => {
    const kept = [
      ...CORE_STORAGE_KEYS,
      ...CORE_STORAGE_PREFIXES.map((prefix) => `${prefix}one`),
      'pcl.person.last',
    ];
    for (const key of kept) localStorage.setItem(key, 'x');
    localStorage.setItem('com.example.draft', 'x');
    localStorage.setItem('module:com.example:user%3Aada:k', 'x');

    forgetBrowserState(storages);

    expect(Object.keys(localStorage)).not.toContain('com.example.draft');
    expect(Object.keys(localStorage)).not.toContain(
      'module:com.example:user%3Aada:k',
    );
    expect(Object.keys(localStorage).sort()).toEqual(kept.sort());
  });

  it('copes with a browser that gives no storage', () => {
    expect(() => {
      forgetBrowserState({ local: null, session: null });
    }).not.toThrow();
    expect(takeSessionEndedMark({ local: null, session: null })).toBe(false);
  });
});

describe('forgetting the origin data', () => {
  // A request the way IndexedDB hands one over: callbacks are set after the
  // call, and one of them fires later.
  const request = (fire: 'onsuccess' | 'onerror' | 'onblocked') => {
    const handlers: Record<string, unknown> = {};

    queueMicrotask(() => {
      const handler = handlers[fire];
      if (typeof handler === 'function') (handler as () => void)();
    });

    return new Proxy(handlers, {
      set: (target, key, value) => {
        target[String(key)] = value;

        return true;
      },
    }) as unknown as ReturnType<
      NonNullable<OriginData['indexedDB']>['deleteDatabase']
    >;
  };

  it('deletes every database, cache and service worker registration', async () => {
    const deleted: string[] = [];
    const unregistered: string[] = [];
    const removed: string[] = [];
    const data: OriginData = {
      indexedDB: {
        databases: () => Promise.resolve([{ name: 'a' }, { name: 'b' }, {}]),
        deleteDatabase: (name) => {
          deleted.push(name);

          return request('onsuccess');
        },
      },
      caches: {
        keys: () => Promise.resolve(['one', 'two']),
        delete: (name) => {
          removed.push(name);

          return Promise.resolve(true);
        },
      },
      serviceWorker: {
        getRegistrations: () =>
          Promise.resolve([
            {
              unregister: () => {
                unregistered.push('first');

                return Promise.resolve(true);
              },
            },
            {
              unregister: () => {
                unregistered.push('second');

                return Promise.resolve(true);
              },
            },
          ]),
      },
    };

    await forgetOriginData(data);

    expect(deleted).toEqual(['a', 'b']);
    expect(removed).toEqual(['one', 'two']);
    expect(unregistered).toEqual(['first', 'second']);
  });

  it('finishes when a delete is blocked or fails', async () => {
    const data: OriginData = {
      indexedDB: {
        databases: () => Promise.resolve([{ name: 'a' }, { name: 'b' }]),
        deleteDatabase: (name) =>
          request(name === 'a' ? 'onblocked' : 'onerror'),
      },
    };

    await expect(forgetOriginData(data)).resolves.toBeUndefined();
  });

  it('does nothing where the browser gives none of the APIs', async () => {
    await expect(forgetOriginData({})).resolves.toBeUndefined();
  });

  it('keeps the databases where the browser cannot list them', async () => {
    const deleteDatabase = vi.fn(() => request('onsuccess'));

    await forgetOriginData({ indexedDB: { deleteDatabase } });

    expect(deleteDatabase).not.toHaveBeenCalled();
  });

  it('goes on past an API that throws or rejects', async () => {
    const removed: string[] = [];
    const data: OriginData = {
      indexedDB: {
        databases: () => {
          throw new Error('blocked');
        },
        deleteDatabase: () => request('onsuccess'),
      },
      caches: {
        keys: () => Promise.resolve(['one', 'two']),
        delete: (name) => {
          removed.push(name);
          if (name === 'one') return Promise.reject(new Error('refused'));

          return Promise.resolve(true);
        },
      },
      serviceWorker: {
        getRegistrations: () => Promise.reject(new Error('insecure context')),
      },
    };

    await expect(forgetOriginData(data)).resolves.toBeUndefined();
    expect(removed).toEqual(['one', 'two']);
  });

  it('stops waiting for a step that never settles', async () => {
    const data: OriginData = {
      caches: {
        keys: () =>
          new Promise<string[]>(() => {
            // Never settles.
          }),
        delete: () => Promise.resolve(true),
      },
    };
    const started = performance.now();

    await forgetOriginData(data, 50);

    expect(performance.now() - started).toBeLessThan(1000);
  });

  it('empties the real databases and caches of this origin', async () => {
    await new Promise<void>((resolve, reject) => {
      const opened = indexedDB.open('module-data');
      opened.onsuccess = () => {
        opened.result.close();
        resolve();
      };
      opened.onerror = () => {
        reject(new Error('indexedDB refused'));
      };
    });
    await caches.open('module-cache');
    expect((await indexedDB.databases()).map((one) => one.name)).toContain(
      'module-data',
    );

    await forgetOriginData(browserOriginData());

    expect((await indexedDB.databases()).map((one) => one.name)).not.toContain(
      'module-data',
    );
    expect(await caches.keys()).not.toContain('module-cache');
  });
});

describe('which person this browser held last', () => {
  const storage = (over: Pick<Storage, 'getItem' | 'setItem'>): Storage => ({
    length: 0,
    clear: () => undefined,
    key: () => null,
    removeItem: () => undefined,
    ...over,
  });

  it('is null when nobody was recorded, and the person once recorded', () => {
    expect(lastPerson(storages)).toBeNull();

    rememberPerson('user:ada', storages);

    expect(lastPerson(storages)).toBe('user:ada');
  });

  it('is kept when a person leaves', () => {
    rememberPerson('user:ada', storages);

    forgetBrowserState(storages);

    expect(lastPerson(storages)).toBe('user:ada');
  });

  it('is null when the storage is blocked, and recording throws nothing', () => {
    const blocked = storage({
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('blocked');
      },
    });

    expect(lastPerson({ local: blocked, session: null })).toBeNull();
    expect(lastPerson({ local: null, session: null })).toBeNull();
    expect(() => {
      rememberPerson('user:ada', { local: blocked, session: null });
    }).not.toThrow();
  });
});

describe('clearing what an earlier person left', () => {
  it('removes what a module stored and records the person', async () => {
    localStorage.setItem('acme.notes', 'x');

    await forgetEarlierPerson('user:ada', storages, {});

    expect(localStorage.getItem('acme.notes')).toBeNull();
    expect(lastPerson(storages)).toBe('user:ada');
  });

  it('still clears when the storage refuses the record', async () => {
    localStorage.setItem('acme.notes', 'x');
    const full: Storage = {
      length: localStorage.length,
      clear: () => undefined,
      key: (index) => localStorage.key(index),
      getItem: (key) => localStorage.getItem(key),
      removeItem: (key) => {
        localStorage.removeItem(key);
      },
      setItem: () => {
        throw new DOMException('full', 'QuotaExceededError');
      },
    };

    await forgetEarlierPerson('user:ada', { local: full, session: null }, {});

    expect(localStorage.getItem('acme.notes')).toBeNull();
  });
});
