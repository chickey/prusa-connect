// A screen that throws must not take the navigation with it, moving between
// addresses one screen serves must not remount it, and a failure links to
// Diagnostics only where the person can follow the link.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import { locale } from '@prusa/connect-ui/i18n';

import fixtures from '../test/ux/fixtures/api.json';
import { screen } from '../test/screen-probe';
import { startLocale } from './lib/i18n';
import type * as Isolation from './lib/isolation';

// The app asks the router to hand isolated module tabs to the browser. The
// call goes through as it is, and its arguments are kept.
const isolation = vi.hoisted(() => ({
  calls: [] as Parameters<typeof Isolation.isolateModuleTabs>[],
}));
vi.mock('./lib/isolation', async (original) => {
  const real = await original<typeof Isolation>();

  return {
    ...real,
    isolateModuleTabs: (
      ...args: Parameters<typeof real.isolateModuleTabs>
    ): ReturnType<typeof real.isolateModuleTabs> => {
      isolation.calls.push(args);

      return real.isolateModuleTabs(...args);
    },
  };
});

// The first run finishes at once, so the test reads what the app does after
// it rather than the wizard itself.
vi.mock('./lib/first-run.svelte', async () => ({
  default: (await import('../test/finishing-first-run.svelte')).default,
}));

vi.mock('./lib/screens', async () => {
  const { default: Counting } = await import('../test/counting-screen.svelte');
  const { default: Diagnostics } =
    await import('./lib/screens/diagnostics.svelte');
  const { default: Extensions } =
    await import('./lib/screens/extensions.svelte');
  const { default: Server } = await import('./lib/screens/server.svelte');

  return {
    screenFor: (pattern: string | undefined) => {
      if (pattern === '/settings/diagnostics') return Diagnostics;
      if (pattern === '/settings/extensions') return Extensions;
      if (pattern?.startsWith('/settings/server/') === true) return Server;

      return Counting;
    },
  };
});

interface Fixture {
  status: number;
  type: string;
  body: string;
}

const go = (path: string): void => {
  history.pushState(null, '', path);
  dispatchEvent(new PopStateEvent('popstate'));
};

// Answers from the recorded fixtures, with some rows replaced. A list of
// rows answers in turn, the last one again. Answers how often each path was
// asked.
const serve = (
  replaced: Record<string, Fixture | Fixture[]> = {},
): Record<string, number> => {
  const calls: Record<string, number> = {};
  const table = { ...(fixtures as Record<string, Fixture>), ...replaced };
  vi.stubGlobal(
    'fetch',
    vi.fn((input: Request | string, init?: RequestInit) => {
      const href = typeof input === 'string' ? input : input.url;
      const method =
        typeof input === 'string' ? (init?.method ?? 'GET') : input.method;
      const key = `${method} ${new URL(href, location.href).pathname}`;
      const n = calls[key] ?? 0;
      calls[key] = n + 1;
      const rows = table[key];
      const row = Array.isArray(rows)
        ? rows[Math.min(n, rows.length - 1)]
        : rows;

      return Promise.resolve(
        new Response(row?.body ?? '{}', {
          status: row?.status ?? 404,
          headers: { 'content-type': row?.type ?? 'application/json' },
        }),
      );
    }),
  );

  return calls;
};

// A recorded answer with some fields of its body replaced.
const withBody = (key: string, patch: Record<string, unknown>): Fixture => {
  const row = (fixtures as Record<string, Fixture>)[key];

  return {
    status: 200,
    type: 'application/json',
    body: JSON.stringify({
      ...(JSON.parse(row?.body ?? '{}') as Record<string, unknown>),
      ...patch,
    }),
  };
};

const refused: Fixture = {
  status: 401,
  type: 'application/json',
  body: '{"title":"Unauthorized","status":401}',
};

const report = (): Element | null =>
  document.querySelector('a[href="/settings/diagnostics"][class~="underline"]');

// The person the recorded fixtures describe.
const RECORDED_PERSON = 'user:operator';

beforeEach(() => {
  serve();
  localStorage.clear();
  sessionStorage.clear();
  // This browser held that person last, so a sign-in clears nothing the
  // test stored.
  localStorage.setItem('pcl.person.last', RECORDED_PERSON);
  screen.mounts = 0;
  screen.registry = undefined;
  screen.failing = false;
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('isolated module tabs', () => {
  it('asks the router to hand them to the browser, from the registry its screens read', async () => {
    isolation.calls = [];
    const { default: App } = await import('./app.svelte');

    await render(App);

    await expect.element(page.getByRole('navigation').first()).toBeVisible();
    await expect.poll(() => screen.registry).toBeDefined();
    expect(isolation.calls).toHaveLength(1);
    const [router, registry, read] = isolation.calls[0] ?? [];
    expect(router).toBeDefined();
    // The registry the module loader fills, which the printer's tab strip
    // reads too.
    expect(registry).toBe(screen.registry);
    // The browser's own reading of the document is left in place.
    expect(read).toBeUndefined();
  });
});

describe('the application boundary', () => {
  it('keeps the navigation standing when one screen cannot be drawn', async () => {
    screen.failing = true;
    const { default: App } = await import('./app.svelte');

    await render(App);

    await expect.element(page.getByText('Something broke')).toBeVisible();
    await expect.element(page.getByRole('navigation').first()).toBeVisible();
  });

  it('keeps the screen mounted across addresses it serves', async () => {
    const { default: App } = await import('./app.svelte');

    await render(App);
    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();
    const mounts = screen.mounts;

    go('/printers/one/telemetry');
    go('/printers/one/cameras');

    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();
    expect(screen.mounts).toBe(mounts);
  });

  it('draws a failed screen again after a move to another address', async () => {
    screen.failing = true;
    const { default: App } = await import('./app.svelte');

    await render(App);
    await expect.element(page.getByText('Something broke')).toBeVisible();

    screen.failing = false;
    go('/printers/two');

    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();
    await expect
      .element(page.getByText('Something broke'))
      .not.toBeInTheDocument();
  });

  it('offers no report link before sign-in', async () => {
    serve({
      'GET /api/v1/principal': refused,
      'POST /api/v1/auth/login': refused,
    });
    const { default: App } = await import('./app.svelte');

    await render(App);
    await page.getByLabelText('Username').fill('demo');
    await page.getByLabelText('Password').fill('wrong');
    await page.getByRole('button', { name: 'Sign in' }).click();

    await expect.element(page.getByRole('alert')).toBeVisible();
    expect(report()).toBeNull();
  });

  it('offers no report link on Diagnostics itself', async () => {
    const { default: App } = await import('./app.svelte');

    await render(App);
    go('/settings/diagnostics');
    await page.getByRole('checkbox', { name: /agree to share it/ }).click();
    await page.getByRole('button', { name: 'Download diagnostics' }).click();

    await expect.element(page.getByRole('alert')).toBeVisible();
    expect(report()).toBeNull();
  });

  // ADR-20261019-h76 rule 15, through the app's own wiring rather than a test copy of
  // it: the catalogue reads the key from GET /api/v1/ui.
  it('tells the Extensions page that the operator switched modules off', async () => {
    const ui = (fixtures as Record<string, Fixture>)['GET /api/v1/ui'];
    serve({
      'GET /api/v1/ui': {
        status: 200,
        type: 'application/json',
        body: JSON.stringify({
          ...(JSON.parse(ui?.body ?? '{}') as Record<string, unknown>),
          modules: false,
        }),
      },
    });
    const { default: App } = await import('./app.svelte');

    await render(App);
    go('/settings/extensions');

    await expect
      .element(
        page
          .getByText(/installs no extension and runs none it installed/u)
          .first(),
      )
      .toBeVisible();
  });

  // The banner shows a restart wait on every page, so moving to another page
  // must leave the wait running.
  it('keeps a restart wait across a change of page', async () => {
    const ui = (fixtures as Record<string, Fixture>)['GET /api/v1/ui'];
    const json = (body: unknown, status = 200): Fixture => ({
      status,
      type: 'application/json',
      body: JSON.stringify(body),
    });
    serve({
      'GET /api/v1/ui': json({
        ...(JSON.parse(ui?.body ?? '{}') as Record<string, unknown>),
        modules: false,
        safe_mode: { reason: 'restart', since: '2026-10-30T09:12:00Z' },
      }),
      'GET /api/v1/server/version': json({ version: '1.2.0' }),
      'GET /api/v1/server/upgrade/history': json([]),
      'POST /api/v1/server/restart': json({}, 202),
    });
    const { default: App } = await import('./app.svelte');

    await render(App);
    await page.getByRole('button', { name: 'Restart normally' }).click();
    await expect
      .element(page.getByRole('button', { name: 'Restarting…' }))
      .toBeVisible();

    go('/settings/extensions');
    await new Promise((resolve) => setTimeout(resolve, 300));

    await expect
      .element(page.getByRole('button', { name: 'Restarting…' }))
      .toBeVisible();
  });

  // The Server room reads core.upgrade.enabled from GET /api/v1/ui, through
  // the app's own wiring rather than a test copy of it.
  describe('with upgrades switched off', () => {
    const asked = (): string[] =>
      vi
        .mocked(fetch)
        .mock.calls.map(
          ([input]) =>
            new URL(
              typeof input === 'string' ? input : (input as Request).url,
              location.href,
            ).pathname,
        );

    beforeEach(() => {
      const ui = (fixtures as Record<string, Fixture>)['GET /api/v1/ui'];
      const json = (body: unknown): Fixture => ({
        status: 200,
        type: 'application/json',
        body: JSON.stringify(body),
      });
      serve({
        'GET /api/v1/ui': json({
          ...(JSON.parse(ui?.body ?? '{}') as Record<string, unknown>),
          upgrades: false,
        }),
        'GET /api/v1/server/version': json({ version: '1.2.0' }),
      });
    });

    it('draws no Updates and no Backups tab, and keeps the restart', async () => {
      const { default: App } = await import('./app.svelte');

      await render(App);
      go('/settings/server/overview');

      await expect.element(page.getByText('1.2.0')).toBeVisible();
      await expect
        .element(page.getByRole('button', { name: 'Restart in safe mode' }))
        .toBeVisible();
      await expect
        .element(page.getByRole('tab', { name: 'Overview', exact: true }))
        .toBeVisible();
      expect(
        page.getByRole('tab', { name: 'Updates', exact: true }).elements(),
      ).toEqual([]);
      expect(
        page.getByRole('tab', { name: 'Backups', exact: true }).elements(),
      ).toEqual([]);
      expect(
        asked().filter(
          (path) =>
            path.startsWith('/api/v1/server/upgrade') ||
            path.startsWith('/api/v1/server/backups') ||
            path.startsWith('/api/v1/server/beta-portal-pairing'),
        ),
      ).toEqual([]);
    });

    it.each(['/settings/server/updates', '/settings/server/backups'])(
      'answers %s with the not-found screen',
      async (address) => {
        const { default: App } = await import('./app.svelte');

        await render(App);
        go(address);

        await expect.element(page.getByText(address)).toBeVisible();
        expect(
          document.querySelector('[data-slot="not-found"]'),
        ).not.toBeNull();
      },
    );
  });
});

describe('the skin', () => {
  afterEach(() => {
    localStorage.removeItem('skin');
  });

  it('forgets a skin an older build stored', async () => {
    localStorage.setItem('skin', 'slicer');
    history.pushState(null, '', '/printers/one');
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { useServerAppearance: true } });
    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();

    expect(localStorage.getItem('skin')).toBeNull();
  });
});

// core.frontend.default_language opens the page in its language when this
// browser asks for none the app has, and gives way to one it asks for. The
// sign-in screen is drawn in it too, because GET /api/v1/ui takes no
// credential.
describe('the language of this deployment', () => {
  const speaking = (language: string): void => {
    serve({
      'GET /api/v1/principal': refused,
      'GET /api/v1/ui': withBody('GET /api/v1/ui', {
        default_language: language,
      }),
    });
  };

  afterEach(() => {
    startLocale(['en']);
  });

  it('draws the sign-in screen in it when the browser asks for no language the app has', async () => {
    startLocale(['ja']);
    speaking('cs');
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { useServerAppearance: true } });

    await expect
      .element(page.getByRole('button', { name: 'Přihlásit se' }))
      .toBeVisible();
    expect(locale.current).toBe('cs');
  });

  // The first screen waits for the settings, so a read that fails must
  // still let it draw, with the defaults.
  it('draws the sign-in screen in English when the settings cannot be read', async () => {
    startLocale(['ja']);
    serve({
      'GET /api/v1/principal': refused,
      'GET /api/v1/ui': { ...refused, status: 500 },
    });
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { useServerAppearance: true } });

    await expect
      .element(page.getByRole('button', { name: 'Sign in' }))
      .toBeVisible();
    expect(locale.current).toBe('en');
  });

  it('gives way to a language the browser asks for', async () => {
    startLocale(['de-DE']);
    speaking('cs');
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { useServerAppearance: true } });

    // German holds no line for the field, so it falls back to English.
    await expect.element(page.getByLabelText('Username')).toBeVisible();
    expect(locale.current).toBe('de');
  });
});

// GET /api/v1/ui is read once per page. The first run restarts the server
// with new settings and the page does not reload, so the app reads it again
// when the first run finishes; a read that failed is tried again at sign-in.
describe('the settings of this deployment', () => {
  // Czech names this deployment, for a browser that asks for no language
  // the app has.
  const named = (title: string, language = 'cs'): Fixture =>
    withBody('GET /api/v1/ui', { title, default_language: language });
  const setupIn = (state: string): Fixture =>
    withBody('GET /api/v1/setup', { state });

  beforeEach(() => {
    startLocale(['ja']);
  });

  afterEach(() => {
    startLocale(['en']);
  });

  it('is read once on a page whose person is signed in', async () => {
    const calls = serve();
    const { default: App } = await import('./app.svelte');

    await render(App);
    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();

    expect(calls['GET /api/v1/ui']).toBe(1);
  });

  it('is read again, its language too, when the first run finishes', async () => {
    const calls = serve({
      'GET /api/v1/ui': [
        named('Before the first run', 'en'),
        named('Workshop'),
      ],
      'GET /api/v1/setup': [setupIn('pending'), setupIn('done')],
    });
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { useServerAppearance: true } });

    await expect
      .element(page.getByLabelText('Workshop').first())
      .toBeInTheDocument();
    expect(calls['GET /api/v1/ui']).toBe(2);
    expect(locale.current).toBe('cs');
  });

  it('is tried again, its language too, at sign-in when the first read failed', async () => {
    const calls = serve({
      'GET /api/v1/ui': [{ ...refused, status: 500 }, named('Workshop')],
    });
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { useServerAppearance: true } });

    await expect
      .element(page.getByLabelText('Workshop').first())
      .toBeInTheDocument();
    expect(calls['GET /api/v1/ui']).toBe(2);
    expect(locale.current).toBe('cs');
  });
});

describe('the page around a sign-in', () => {
  const startPage = vi.fn<(address: string) => void>();

  // A core that knows nobody until a password is posted, and then knows the
  // person the recorded fixtures describe.
  const serveSigningIn = (accepts: boolean): void => {
    let signedIn = false;
    const table = fixtures as Record<string, Fixture>;
    vi.stubGlobal(
      'fetch',
      vi.fn((input: Request | string, init?: RequestInit) => {
        const href = typeof input === 'string' ? input : input.url;
        const method =
          typeof input === 'string' ? (init?.method ?? 'GET') : input.method;
        const key = `${method} ${new URL(href, location.href).pathname}`;
        if (key === 'POST /api/v1/auth/login') {
          signedIn = accepts;

          return Promise.resolve(
            new Response(accepts ? '{}' : refused.body, {
              status: accepts ? 200 : 401,
              headers: { 'content-type': 'application/json' },
            }),
          );
        }
        const row =
          key === 'GET /api/v1/principal' && !signedIn ? refused : table[key];

        return Promise.resolve(
          new Response(row?.body ?? '{}', {
            status: row?.status ?? 404,
            headers: { 'content-type': row?.type ?? 'application/json' },
          }),
        );
      }),
    );
  };

  beforeEach(() => {
    startPage.mockClear();
    history.replaceState(null, '', '/');
  });

  it('draws the sign-in without reading which modules to load', async () => {
    serveSigningIn(true);
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { startPage } });
    await expect.element(page.getByLabelText('Username')).toBeVisible();

    const asked = vi
      .mocked(fetch)
      .mock.calls.map(
        ([input]) =>
          new URL(
            typeof input === 'string' ? input : (input as Request).url,
            location.href,
          ).pathname,
      );
    expect(asked).not.toContain('/api/v1/resources');
  });

  const signIn = async (): Promise<void> => {
    await page.getByLabelText('Username').fill('operator');
    await page.getByLabelText('Password').fill('secret');
    await page.getByRole('button', { name: 'Sign in' }).click();
  };

  // A listing of databases the test settles itself, so the clearing is held
  // for as long as the test wants.
  const holdClearing = (): { release: () => void } => {
    let release: () => void = () => undefined;
    vi.spyOn(indexedDB, 'databases').mockReturnValue(
      new Promise((resolve) => {
        release = () => {
          resolve([]);
        };
      }),
    );

    return { release };
  };

  // Long enough for the module listing to have been read and a screen drawn.
  const tick = (): Promise<void> =>
    new Promise((resolve) => setTimeout(resolve, 300));

  it('clears before any screen draws when a password signs in on a browser that held nobody', async () => {
    const held = holdClearing();
    localStorage.removeItem('pcl.person.last');
    localStorage.setItem('acme.notes', 'x');
    serveSigningIn(true);
    const { default: App } = await import('./app.svelte');
    await render(App, { props: { startPage } });

    await signIn();

    await expect.poll(() => localStorage.getItem('acme.notes')).toBeNull();
    expect(localStorage.getItem('pcl.person.last')).toBe(RECORDED_PERSON);
    await tick();
    expect(screen.mounts).toBe(0);
    held.release();
    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();
    expect(startPage).not.toHaveBeenCalled();
    vi.restoreAllMocks();
  });

  it('keeps the page and what a module stored when the same person signs in again', async () => {
    localStorage.setItem('acme.notes', 'x');
    serveSigningIn(true);
    const { default: App } = await import('./app.svelte');
    await render(App, { props: { startPage } });

    await signIn();

    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();
    expect(startPage).not.toHaveBeenCalled();
    expect(localStorage.getItem('acme.notes')).toBe('x');
  });

  it('clears before any screen draws when the page arrives signed in as another person', async () => {
    const held = holdClearing();
    history.replaceState(null, '', '/printers/one');
    localStorage.setItem('pcl.person.last', 'user:grace');
    localStorage.setItem('acme.notes', 'x');
    serve();
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { startPage } });

    await expect.poll(() => localStorage.getItem('acme.notes')).toBeNull();
    expect(localStorage.getItem('pcl.person.last')).toBe(RECORDED_PERSON);
    await tick();
    expect(screen.mounts).toBe(0);
    held.release();
    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();
    expect(startPage).not.toHaveBeenCalled();
    vi.restoreAllMocks();
  });

  it('still ends at the address a sign-in through a provider carried, after it cleared', async () => {
    localStorage.setItem('pcl.person.last', 'user:grace');
    sessionStorage.setItem('pcl.signin.return', '?next=/jobs');
    serve();
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { startPage } });

    await expect.poll(() => location.pathname).toBe('/jobs');
    expect(sessionStorage.getItem('pcl.signin.return')).toBeNull();
    history.replaceState(null, '', '/');
  });

  it('says the session ended on the page that replaces one whose session expired', async () => {
    serveSigningIn(true);
    const { default: App } = await import('./app.svelte');

    await render(App, { props: { startPage, endedBefore: true } });

    await expect.element(page.getByLabelText('Username')).toBeVisible();
    await expect.element(page.getByRole('alert')).toBeVisible();
  });
});

describe('the page when another person is signed in', () => {
  const startPage = vi.fn<(address: string) => void>();

  it('loads a new document and does not draw the screen again for the new person in this one', async () => {
    startPage.mockClear();
    history.replaceState(null, '', '/printers/one');
    let who = 'operator';
    let expired = false;
    const table = fixtures as Record<string, Fixture>;
    vi.stubGlobal(
      'fetch',
      vi.fn((input: Request | string, init?: RequestInit) => {
        const href = typeof input === 'string' ? input : input.url;
        const method =
          typeof input === 'string' ? (init?.method ?? 'GET') : input.method;
        const key = `${method} ${new URL(href, location.href).pathname}`;
        if (key === 'GET /api/v1/resources' && expired) {
          expired = false;

          return Promise.resolve(
            new Response(refused.body, {
              status: 401,
              headers: { 'content-type': 'application/json' },
            }),
          );
        }
        const row = table[key];
        const body =
          key === 'GET /api/v1/principal'
            ? (row?.body ?? '{}').replaceAll('user:operator', `user:${who}`)
            : (row?.body ?? '{}');

        return Promise.resolve(
          new Response(body, {
            status: row?.status ?? 404,
            headers: { 'content-type': row?.type ?? 'application/json' },
          }),
        );
      }),
    );
    const { default: App } = await import('./app.svelte');
    const { client } = await import('./lib/client');
    await render(App, { props: { startPage } });
    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();
    const mounted = screen.mounts;
    who = 'grace';
    expired = true;
    await client.listResources().catch(() => undefined);

    await expect.poll(() => startPage.mock.calls.length).toBe(1);
    await new Promise((resolve) => setTimeout(resolve, 300));
    expect(screen.mounts).toBe(mounted);
    expect(localStorage.getItem('pcl.person.last')).toBe('user:grace');
    vi.unstubAllGlobals();
  });
});

describe('the page when the session ends', () => {
  const startPage = vi.fn<(address: string) => void>();

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('draws nothing of the old document while the origin is cleared, and loads the new one after the wait', async () => {
    startPage.mockClear();
    // A database deletion that never answers.
    vi.spyOn(indexedDB, 'databases').mockReturnValue(
      new Promise(() => undefined),
    );
    let ended = false;
    const table = fixtures as Record<string, Fixture>;
    vi.stubGlobal(
      'fetch',
      vi.fn((input: Request | string, init?: RequestInit) => {
        const href = typeof input === 'string' ? input : input.url;
        const method =
          typeof input === 'string' ? (init?.method ?? 'GET') : input.method;
        const key = `${method} ${new URL(href, location.href).pathname}`;
        const row =
          ended &&
          (key === 'GET /api/v1/principal' || key === 'GET /api/v1/resources')
            ? refused
            : table[key];

        return Promise.resolve(
          new Response(row?.body ?? '{}', {
            status: row?.status ?? 404,
            headers: { 'content-type': row?.type ?? 'application/json' },
          }),
        );
      }),
    );
    const { default: App } = await import('./app.svelte');
    const { client } = await import('./lib/client');
    await render(App, { props: { startPage } });
    await expect
      .element(page.getByTestId('counting-screen'))
      .toBeInTheDocument();

    ended = true;
    await client.listResources().catch(() => undefined);

    await new Promise((resolve) => setTimeout(resolve, 500));
    await expect
      .element(page.getByLabelText('Username'))
      .not.toBeInTheDocument();
    expect(startPage).not.toHaveBeenCalled();
    await expect
      .poll(() => startPage.mock.calls.length, { timeout: 4000 })
      .toBe(1);
    await expect
      .element(page.getByLabelText('Username'))
      .not.toBeInTheDocument();
    vi.unstubAllGlobals();
  });

  it('does not undo a leave that began while the earlier person was being cleared', async () => {
    startPage.mockClear();
    let release: () => void = () => undefined;
    vi.spyOn(indexedDB, 'databases').mockReturnValue(
      new Promise((resolve) => {
        release = () => {
          resolve([]);
        };
      }),
    );
    localStorage.setItem('pcl.person.last', 'user:grace');
    let ended = false;
    const table = fixtures as Record<string, Fixture>;
    vi.stubGlobal(
      'fetch',
      vi.fn((input: Request | string, init?: RequestInit) => {
        const href = typeof input === 'string' ? input : input.url;
        const method =
          typeof input === 'string' ? (init?.method ?? 'GET') : input.method;
        const key = `${method} ${new URL(href, location.href).pathname}`;
        const row =
          ended &&
          (key === 'GET /api/v1/principal' || key === 'GET /api/v1/resources')
            ? refused
            : table[key];

        return Promise.resolve(
          new Response(row?.body ?? '{}', {
            status: row?.status ?? 404,
            headers: { 'content-type': row?.type ?? 'application/json' },
          }),
        );
      }),
    );
    const { default: App } = await import('./app.svelte');
    const { client } = await import('./lib/client');
    await render(App, { props: { startPage } });
    await new Promise((resolve) => setTimeout(resolve, 300));

    ended = true;
    await client.listResources().catch(() => undefined);
    await new Promise((resolve) => setTimeout(resolve, 300));
    release();

    await expect.poll(() => startPage.mock.calls.length).toBe(1);
    await expect
      .element(page.getByLabelText('Username'))
      .not.toBeInTheDocument();
    expect(screen.mounts).toBe(0);
    vi.unstubAllGlobals();
  });
});
