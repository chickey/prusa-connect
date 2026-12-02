import { expect, test, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import { phaseSource } from '../portal-pairing/story-source';
import OnlineUpdate from './online-update.svelte';
import {
  maintenanceSource,
  preparedUpgrade,
  storyVersion,
} from './story-source';

const limited = {
  code: 'core.resource/UPGRADE_SERVER_LIMITED',
  message: 'the update server asks to wait 300 seconds',
  params: { retry_after_seconds: 300 },
  status: 429,
  traceId: undefined,
};

test('says how long to wait when the update server limits this server', async () => {
  const refreshReleases = vi.fn(() => Promise.resolve());
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        releaseError: limited,
        releaseRetryAt: Date.now() + 300_000,
        refreshReleases,
      }),
    },
  });

  await expect
    .element(page.getByText('Too many release requests'))
    .toBeVisible();
  await expect.element(page.getByText(/try again in 5 min/)).toBeVisible();
  await expect
    .element(page.getByRole('button', { name: 'Retry releases' }))
    .toBeDisabled();
  expect(page.getByText('core.resource/UPGRADE_SERVER_LIMITED').query()).toBe(
    null,
  );
});

test('allows a retry once the wait is over', async () => {
  const refreshReleases = vi.fn(() => Promise.resolve());
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        releaseError: limited,
        releaseRetryAt: Date.now() - 1000,
        refreshReleases,
      }),
    },
  });

  await expect
    .element(
      page.getByText('The wait is over. You can ask for the releases again.'),
    )
    .toBeVisible();
  await page.getByRole('button', { name: 'Retry releases' }).click();

  expect(refreshReleases).toHaveBeenCalledOnce();
});

test('points at the pairing instead of repeating the refusal', async () => {
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        releaseError: {
          code: 'core.resource/BETA_PORTAL_PAIRING_NEEDED',
          message:
            'pair this server with the Beta Portal to read online updates',
          params: {},
          status: 409,
          traceId: undefined,
        },
      }),
    },
  });

  await expect
    .element(page.getByText(/Beta Portal below, and its releases show here/))
    .toBeVisible();
  expect(
    page.getByText('core.resource/BETA_PORTAL_PAIRING_NEEDED').query(),
  ).toBe(null);
  expect(page.getByRole('button', { name: 'Retry releases' }).query()).toBe(
    null,
  );
});

test('names GitHub as the source while the server is not paired', async () => {
  await render(OnlineUpdate, { props: { source: maintenanceSource() } });

  await expect
    .element(page.getByRole('heading', { name: 'Releases from GitHub' }))
    .toBeVisible();
  await expect
    .element(page.getByText(/public releases of prusa3d\/prusa-connect/))
    .toBeVisible();
});

test('names the Beta Portal as the source while the server is paired', async () => {
  await render(OnlineUpdate, {
    props: { source: maintenanceSource({ portal: phaseSource('paired') }) },
  });

  await expect
    .element(
      page.getByRole('heading', { name: 'Releases from the Beta Portal' }),
    )
    .toBeVisible();
  expect(
    page.getByRole('heading', { name: 'Releases from GitHub' }).query(),
  ).toBe(null);
  await expect
    .element(page.getByRole('button', { name: 'Disconnect' }))
    .toBeVisible();
});

test('keeps GitHub when the configuration names a repository', async () => {
  const source = maintenanceSource({ portal: phaseSource('paired') });
  await render(OnlineUpdate, {
    props: {
      source: {
        ...source,
        version: {
          ...source.version!,
          update_portal: false,
          update_repository: 'acme/core',
        },
      },
    },
  });

  await expect
    .element(page.getByText(/public releases of acme\/core/))
    .toBeVisible();
});
const asset = (name: string) => ({
  name,
  url: `https://example.com/${name}`,
  size: 1,
});
const releaseOf = (version: string) => ({
  version,
  name: `Release ${version}`,
  notes: '',
  published_at: '2026-11-24T18:01:38Z',
  prerelease: false,
  binary: asset('prusa_connect_amd64'),
  sums: asset('SHA256SUMS'),
  signature: asset('SHA256SUMS.sig'),
});

test('marks the staged release and holds the others while it is under way', async () => {
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        releases: [releaseOf('1.4.0'), releaseOf('1.3.0')],
        upgrade: preparedUpgrade(),
      }),
    },
  });

  await expect
    .element(page.getByRole('button', { name: 'Already staged' }))
    .toBeDisabled();
  await expect
    .element(page.getByRole('button', { name: 'Stage', exact: true }))
    .toBeDisabled();
});

test('offers every release again once the update is finished', async () => {
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        releases: [releaseOf('1.3.0')],
        upgrade: { ...preparedUpgrade(), state: 'committed' },
      }),
    },
  });

  await expect
    .element(page.getByRole('button', { name: 'Stage', exact: true }))
    .toBeEnabled();
});

test('shows the newest release and folds the older ones', async () => {
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        releases: [releaseOf('1.4.0'), releaseOf('1.3.0'), releaseOf('1.2.5')],
      }),
    },
  });

  await expect
    .element(page.getByRole('heading', { name: 'Release 1.4.0' }))
    .toBeVisible();
  expect(
    page.getByRole('button', { name: 'Stage', exact: true }).all(),
  ).toHaveLength(1);

  await page.getByRole('button', { name: 'Older releases (2)' }).click();

  await expect
    .element(page.getByRole('heading', { name: 'Release 1.2.5' }))
    .toBeVisible();
  expect(
    page.getByRole('button', { name: 'Stage', exact: true }).all(),
  ).toHaveLength(3);
});

test('keeps the notes of a release behind a button that opens a dialog', async () => {
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        releases: [{ ...releaseOf('1.4.0'), notes: 'Faster uploads.' }],
      }),
    },
  });

  expect(page.getByText('Faster uploads.').query()).toBe(null);

  await page.getByRole('button', { name: 'Release notes' }).click();

  const dialog = page.getByRole('dialog', { name: 'Release 1.4.0' });
  await expect.element(dialog.getByText('Faster uploads.')).toBeVisible();
});

test('gives a release with no notes no button', async () => {
  await render(OnlineUpdate, {
    props: { source: maintenanceSource({ releases: [releaseOf('1.4.0')] }) },
  });

  await expect
    .element(page.getByRole('heading', { name: 'Release 1.4.0' }))
    .toBeVisible();
  expect(page.getByRole('button', { name: 'Release notes' }).query()).toBe(
    null,
  );
});

test('folds the pairing of an unpaired server behind a button', async () => {
  await render(OnlineUpdate, { props: { source: maintenanceSource() } });

  await expect
    .element(
      page.getByRole('heading', { name: 'Releases from the Beta Portal' }),
    )
    .toBeVisible();
  await expect
    .element(page.getByText('The Beta Portal is not paired.'))
    .toBeVisible();
  expect(page.getByRole('button', { name: 'Start pairing' }).query()).toBe(
    null,
  );

  await page.getByRole('button', { name: 'Pair', exact: true }).click();

  await expect
    .element(page.getByRole('button', { name: 'Start pairing' }))
    .toBeVisible();
});

test('shows a pairing under way without the button', async () => {
  await render(OnlineUpdate, {
    props: { source: maintenanceSource({ portal: phaseSource('code') }) },
  });

  await expect.element(page.getByText('Pairing code')).toBeVisible();
  expect(page.getByRole('button', { name: 'Pair', exact: true }).query()).toBe(
    null,
  );
});

test('draws the releases of a paired server under the Beta Portal', async () => {
  const screen = await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        portal: phaseSource('paired'),
        releases: [releaseOf('1.4.0')],
      }),
    },
  });

  const portal = screen.container.querySelector('[data-part="portal-source"]');
  expect(portal?.textContent).toContain('Release 1.4.0');
  expect(screen.container.querySelector('[data-part="release-source"]')).toBe(
    null,
  );
});

test('names no source for a server that reports none', async () => {
  const { update_repository: named, ...unnamed } = storyVersion;
  expect(named).toBeDefined();
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        version: unnamed,
        releases: [releaseOf('1.4.0')],
      }),
    },
  });

  await expect
    .element(page.getByRole('heading', { name: 'Available releases' }))
    .toBeVisible();
  expect(page.getByText('Public', { exact: true }).query()).toBe(null);
});

test('says a release is being staged until the server answers', async () => {
  let finish: () => void = () => undefined;
  const stage = vi.fn(
    () =>
      new Promise<void>((resolve) => {
        finish = resolve;
      }),
  );
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({ releases: [releaseOf('1.4.0')], stage }),
    },
  });

  await page.getByRole('button', { name: 'Stage', exact: true }).click();

  await expect
    .element(page.getByRole('button', { name: 'Staging…' }))
    .toBeVisible();

  finish();

  await expect
    .element(page.getByRole('button', { name: 'Stage', exact: true }))
    .toBeVisible();
});

test('shows the GitHub releases while the portal access is suspended', async () => {
  const paired = phaseSource('paired');
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        portal: {
          ...paired,
          status: { state: 'paired', access_suspended: true },
        },
        releases: [releaseOf('1.4.0')],
      }),
    },
  });

  await expect
    .element(page.getByRole('heading', { name: 'Releases from GitHub' }))
    .toBeVisible();
  await expect
    .element(page.getByText(/takes the public releases from GitHub/))
    .toBeVisible();
});

test('describes the buttons of a release by its name', async () => {
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        releases: [{ ...releaseOf('1.4.0'), notes: 'Faster uploads.' }],
      }),
    },
  });

  await expect
    .element(page.getByRole('heading', { name: 'Release 1.4.0', level: 4 }))
    .toBeVisible();
  await expect
    .element(page.getByRole('button', { name: 'Stage', exact: true }))
    .toHaveAccessibleDescription('Release 1.4.0');
  await expect
    .element(page.getByRole('button', { name: 'Release notes' }))
    .toHaveAccessibleDescription('Release 1.4.0');
});

test('offers no pairing when the configuration names the repository', async () => {
  const screen = await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        version: {
          ...storyVersion,
          update_portal: false,
          update_repository: 'acme/core',
        },
      }),
    },
  });

  await expect
    .element(page.getByRole('heading', { name: 'Releases from GitHub' }))
    .toBeVisible();
  expect(screen.container.querySelector('[data-part="portal-source"]')).toBe(
    null,
  );
  expect(page.getByRole('button', { name: 'Pair', exact: true }).query()).toBe(
    null,
  );
});

test('says the configured repository is read on a paired server', async () => {
  await render(OnlineUpdate, {
    props: {
      source: maintenanceSource({
        portal: phaseSource('paired'),
        version: {
          ...storyVersion,
          update_portal: false,
          update_repository: 'acme/core',
        },
      }),
    },
  });

  await expect
    .element(page.getByText(/set to read acme\/core, so the pairing does not/))
    .toBeVisible();
  await expect
    .element(page.getByRole('button', { name: 'Disconnect' }))
    .toBeVisible();
});
