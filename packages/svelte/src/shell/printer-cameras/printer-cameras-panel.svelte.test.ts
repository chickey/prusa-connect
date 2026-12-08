import { createRawSnippet } from 'svelte';
import { describe, expect, it, onTestFinished } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import type { Camera } from '../../data';
import { expectNoViolations } from '../../test/axe';
import {
  CAMERAS,
  declaration,
  fakeSettings,
  listingOf,
  NOT_WRITABLE,
  picturesOf,
  PRINTER,
  PRINTER_NAME,
  pushUrlOf,
} from './cameras.fixtures';
import PrinterCamerasPanel from './printer-cameras-panel.svelte';
import { cameraTools } from './camera-tools.svelte';
import type { PrinterCamerasPanelProps } from './types';

const foot = createRawSnippet((camera: () => string) => ({
  render: () => `<p>section for ${camera()}</p>`,
}));

const draw = (
  settings = fakeSettings(),
  extra: {
    selectedCamera?: string;
    cameras?: readonly Camera[];
    loaded?: boolean;
    withFoot?: boolean;
    watch?: PrinterCamerasPanelProps['watch'];
  } = {},
) =>
  render(PrinterCamerasPanel, {
    props: {
      selectedCamera: extra.selectedCamera,
      deviceId: PRINTER,
      printerName: PRINTER_NAME,
      cameras: extra.cameras ?? listingOf(settings.items),
      loaded: extra.loaded ?? true,
      picturesOf,
      settings,
      pushUrlOf,
      ...(extra.withFoot === true ? { foot } : {}),
      ...(extra.watch === undefined ? {} : { watch: extra.watch }),
    },
  });

const cardOf = (name: string) =>
  page
    .getByRole('heading', { name, level: 2 })
    .element()
    .closest('[data-part="camera"]');

const settingsOf = (name: string): Element | null => {
  const dialog = page.getByRole('dialog', { name: 'Camera settings' }).query();

  return dialog?.querySelector('[data-camera-description]')?.textContent ===
    name
    ? dialog
    : null;
};

const openSettings = async (name: string): Promise<void> => {
  if (settingsOf(name) !== null) return;

  const dialog = page.getByRole('dialog', { name: 'Camera settings' });
  if (dialog.query() !== null) {
    await dialog.getByRole('button', { name: 'Close', exact: true }).click();
    await expect.element(dialog).not.toBeInTheDocument();
  }

  const button = cardOf(name)?.querySelector<HTMLButtonElement>(
    'button[aria-label="Camera settings"]',
  );
  if (button === undefined || button === null)
    throw new Error(`Camera settings is missing for ${name}`);
  await userEvent.click(button);
  await expect.element(dialog).toBeVisible();
  await expect.poll(() => settingsOf(name)).not.toBeNull();
};

// A camera's Information tab is inside its settings panel.
const openInfo = async (name: string): Promise<void> => {
  await openSettings(name);
  const tab = [
    ...(settingsOf(name)?.querySelectorAll('[role="tab"]') ?? []),
  ].find((element) => element.textContent.trim() === 'Information');
  if (tab !== undefined) await userEvent.click(tab);
};

/** The text the camera's open settings panel shows. */
const shownOf = (name: string): string => {
  const dialog = settingsOf(name);

  return (
    dialog?.querySelector('[role="tabpanel"]:not([hidden])')?.textContent ??
    dialog?.textContent ??
    ''
  );
};

const liveStateOf = (name: string): HTMLElement | null =>
  cardOf(name)?.querySelector<HTMLElement>('[data-part="camera-live-state"]') ??
  null;

describe('PrinterCamerasPanel', () => {
  it('keeps module dock actions local to each camera and clears them on removal', async () => {
    const released: string[] = [];
    const moduleOverlay = createRawSnippet((camera: () => Camera) => ({
      render: () => '<span></span>',
      setup: () => {
        const tools = cameraTools();
        if (!tools) throw new Error('Camera dock context is missing');
        const owner = camera().name;
        const capture = createRawSnippet(() => ({
          render: () => `<button type="button">Capture ${owner}</button>`,
        }));
        tools.content = capture;
        return () => {
          if (tools.content === capture) tools.content = undefined;
          released.push(owner);
        };
      },
    }));
    const settings = fakeSettings([
      declaration('bed-cam', 'push', {}),
      declaration('door-cam', 'mjpeg', {}),
    ]);
    const all = listingOf(settings.items);
    const { rerender, unmount } = await render(PrinterCamerasPanel, {
      props: {
        deviceId: PRINTER,
        printerName: PRINTER_NAME,
        cameras: all,
        loaded: true,
        picturesOf,
        settings,
        pushUrlOf,
        overlay: moduleOverlay,
      },
    });
    for (const name of ['bed-cam', 'door-cam']) {
      const dock = cardOf(name)?.querySelector('[data-camera-dock]');
      if (!dock) throw new Error(`Camera dock is missing for ${name}`);
      expect(dock.textContent).toContain(`Capture ${name}`);
      expect(dock.querySelector('button:last-child')?.textContent).toBe(
        `Capture ${name}`,
      );
      expect(dock.querySelectorAll('button')).toHaveLength(
        name === 'bed-cam' ? 2 : 1,
      );
    }
    expect(
      cardOf('bed-cam')?.querySelector('[data-camera-dock]')?.textContent,
    ).not.toContain('Capture door-cam');
    await rerender({
      cameras: all.filter((camera) => camera.name !== 'bed-cam'),
      settings: fakeSettings([declaration('door-cam', 'mjpeg', {})]),
    });
    await expect.poll(() => released).toContain('bed-cam');
    expect(released).not.toContain('door-cam');
    expect(
      cardOf('door-cam')?.querySelector('[data-camera-dock]')?.textContent,
    ).toContain('Capture door-cam');
    await unmount();
    expect(released.sort()).toEqual(['bed-cam', 'door-cam']);
  });

  it.each([320, 390, 414])(
    'keeps %ipx actions reachable with fullscreen at the upper right',
    async (width) => {
      await page.viewport(width, 896);
      onTestFinished(() => page.viewport(414, 896));
      await draw();
      for (const name of ['bed-cam', 'door-cam']) {
        const card = cardOf(name);
        const picture = card?.querySelector('[data-slot="aspect-ratio"]');
        if (!card || !picture) throw new Error('Missing camera picture');
        const image = picture.getBoundingClientRect();
        const c = card.getBoundingClientRect();
        const actions = [
          ...card.querySelectorAll(
            '[data-camera-playback], [data-camera-fullscreen], [data-camera-generic-settings]',
          ),
        ].map((button) => {
          const bounds = button.getBoundingClientRect();
          return {
            width: bounds.width,
            height: bounds.height,
            top: bounds.top,
            right: bounds.right,
            bottom: bounds.bottom,
            left: bounds.left,
            fullscreen: button.hasAttribute('data-camera-fullscreen'),
          };
        });
        expect(actions.length).toBeGreaterThanOrEqual(2);
        for (const action of actions) {
          expect(action.width).toBeGreaterThanOrEqual(44);
          expect(action.height).toBeGreaterThanOrEqual(44);
          if (action.fullscreen) {
            expect(action.top).toBeGreaterThanOrEqual(image.top);
            expect(action.bottom).toBeLessThanOrEqual(image.bottom);
            expect(action.left).toBeGreaterThan(image.left + image.width / 2);
          } else {
            expect(action.top).toBeGreaterThanOrEqual(image.bottom);
          }
          expect(action.bottom).toBeLessThanOrEqual(c.bottom);
          expect(action.left).toBeGreaterThanOrEqual(image.left);
          expect(action.right).toBeLessThanOrEqual(image.right);
        }
        for (let i = 0; i < actions.length; i += 1) {
          for (const other of actions.slice(i + 1)) {
            const action = actions[i]!;
            const overlapX =
              Math.min(action.right, other.right) -
              Math.max(action.left, other.left);
            const overlapY =
              Math.min(action.bottom, other.bottom) -
              Math.max(action.top, other.top);
            expect(overlapX <= 0 || overlapY <= 0).toBe(true);
          }
        }
        const next = card.nextElementSibling;
        if (next?.matches('[data-part="camera"]')) {
          expect(
            Math.max(...actions.map((action) => action.bottom)),
          ).toBeLessThanOrEqual(next.getBoundingClientRect().top);
        }
      }
      await openSettings('door-cam');
      const card = cardOf('door-cam');
      const picture = card?.querySelector('[data-slot="aspect-ratio"]');
      const panel = settingsOf('door-cam');
      if (!card || !picture || !panel)
        throw new Error('Missing camera settings');
      const p = panel.getBoundingClientRect();
      const image = picture.getBoundingClientRect();
      const c = card.getBoundingClientRect();
      const actions = [
        ...card.querySelectorAll(
          '[data-camera-playback], [data-camera-fullscreen], [data-camera-generic-settings]',
        ),
      ].map((button) => button.getBoundingClientRect());
      expect(p.top).toBeGreaterThanOrEqual(image.bottom);
      expect(p.top).toBeGreaterThanOrEqual(
        Math.max(...actions.map((action) => action.bottom)),
      );
      expect(p.left).toBeGreaterThanOrEqual(c.left);
      expect(p.right).toBeLessThanOrEqual(c.right);
      expect(p.bottom).toBeLessThanOrEqual(c.bottom);
      const scrolling = panel.querySelector<HTMLElement>('.overflow-y-auto');
      if (!scrolling) throw new Error('Missing settings scroll region');
      expect(scrolling.getBoundingClientRect().bottom).toBeLessThanOrEqual(
        p.bottom,
      );
      expect(scrolling.scrollWidth).toBeLessThanOrEqual(scrolling.clientWidth);
      await expectNoViolations(card);
      await userEvent.keyboard('{Escape}');
      expect(panel.isConnected).toBe(false);
      expect(document.activeElement?.getAttribute('aria-label')).toBe(
        'Camera settings',
      );
    },
  );

  it('insets wide settings inside the image and restores focus on Escape', async () => {
    await page.viewport(1600, 1000);
    onTestFinished(() => page.viewport(414, 896));
    await draw();
    await openSettings('door-cam');
    const card = cardOf('door-cam');
    const picture = card?.querySelector('[data-slot="aspect-ratio"]');
    const panel = settingsOf('door-cam');
    if (!card || !picture || !panel) throw new Error('Missing camera settings');
    const p = panel.getBoundingClientRect();
    const image = picture.getBoundingClientRect();
    const probe = document.createElement('span');
    probe.style.cssText =
      'position:absolute;inline-size:calc(var(--spacing) * 3);visibility:hidden';
    panel.appendChild(probe);
    const inset = probe.getBoundingClientRect().width;
    probe.remove();
    expect(inset).toBeGreaterThan(0);
    expect(Math.abs(p.top - image.top - inset)).toBeLessThanOrEqual(1);
    expect(Math.abs(image.bottom - p.bottom - inset)).toBeLessThanOrEqual(1);
    expect(Math.abs(image.right - p.right - inset)).toBeLessThanOrEqual(1);
    expect(p.left).toBeGreaterThanOrEqual(image.left);
    await expectNoViolations(card);
    await userEvent.keyboard('{Escape}');
    expect(panel.isConnected).toBe(false);
    expect(document.activeElement?.getAttribute('aria-label')).toBe(
      'Camera settings',
    );
  });

  it('keeps reverse keyboard navigation on uncovered controls', async () => {
    await page.viewport(1600, 1000);
    onTestFinished(() => page.viewport(414, 896));
    await draw();
    await openSettings('door-cam');
    await userEvent.keyboard('{Shift>}{Tab}{/Shift}');
    const focused = document.activeElement;
    if (!(focused instanceof HTMLElement)) throw new Error('No keyboard focus');
    const bounds = focused.getBoundingClientRect();
    const hit = document.elementFromPoint(
      bounds.left + bounds.width / 2,
      bounds.top + bounds.height / 2,
    );
    expect(focused === hit || focused.contains(hit)).toBe(true);
  });

  it('scrolls narrow settings to a control reached by keyboard', async () => {
    await page.viewport(320, 320);
    onTestFinished(() => page.viewport(414, 896));
    await draw();
    await openSettings('door-cam');
    const panel = settingsOf('door-cam');
    const scrolling = panel?.querySelector<HTMLElement>('.overflow-y-auto');
    const save = panel?.querySelector<HTMLButtonElement>(
      'button[type="submit"]',
    );
    if (!panel || !scrolling || !save) throw new Error('Missing camera form');
    await userEvent.fill(
      page.getByLabelText('Snapshot address'),
      'http://camera.local/changed.jpg',
    );
    if (!(panel instanceof HTMLElement))
      throw new Error('Missing focus target');
    panel.focus({ preventScroll: true });
    expect(scrolling.scrollHeight).toBeGreaterThan(scrolling.clientHeight);
    for (let i = 0; i < 20 && document.activeElement !== save; i += 1) {
      await userEvent.keyboard('{Tab}');
    }
    expect(document.activeElement).toBe(save);
    expect(scrolling.scrollTop).toBeGreaterThan(0);
    const region = scrolling.getBoundingClientRect();
    const button = save.getBoundingClientRect();
    expect(button.top).toBeGreaterThanOrEqual(region.top - 1);
    expect(button.bottom).toBeLessThanOrEqual(region.bottom + 1);
  });

  it('closes only the local camera panel and restores its own opener', async () => {
    await draw();
    await openSettings('bed-cam');
    const first = settingsOf('bed-cam');
    const opener = cardOf('door-cam')?.querySelector<HTMLButtonElement>(
      'button[aria-label="Camera settings"]',
    );
    if (!first || !opener) throw new Error('Missing camera panel or opener');
    await userEvent.click(opener);
    expect(document.querySelectorAll('[data-camera-settings]')).toHaveLength(2);
    await userEvent.keyboard('{Escape}');
    expect(document.querySelectorAll('[data-camera-settings]')).toHaveLength(1);
    expect(first.isConnected).toBe(true);
    expect(document.activeElement).toBe(opener);
  });

  it('draws each camera from its still frame until a person plays its live view', async () => {
    await draw();

    const name = `The camera bed-cam on ${PRINTER_NAME}`;
    await expect
      .element(page.getByRole('img', { name }))
      .toHaveAttribute('src', expect.stringContaining('#still-bed-cam'));

    await page.getByRole('button', { name: 'Play bed-cam live' }).click();
    await expect
      .element(page.getByRole('img', { name }))
      .toHaveAttribute('src', expect.stringContaining('#live-bed-cam'));
    await expect.poll(() => liveStateOf('bed-cam')?.textContent).toBe('Live');
    await expect.element(liveStateOf('bed-cam')).toBeVisible();
    expect(liveStateOf('bed-cam')?.getAttribute('role')).toBe('status');

    await page.getByRole('button', { name: 'Stop bed-cam' }).click();
    await expect
      .element(page.getByRole('img', { name }))
      .toHaveAttribute('src', expect.stringContaining('#still-bed-cam'));
    expect(liveStateOf('bed-cam')).toBeNull();
  });

  it('starts a camera added again under the name of one that played on its still frame', async () => {
    const settings = fakeSettings();
    const all = listingOf(settings.items);
    const { rerender } = await draw(settings);

    await page.getByRole('button', { name: 'Play bed-cam live' }).click();
    await rerender({
      cameras: all.filter((camera) => camera.name !== 'bed-cam'),
    });
    await rerender({ cameras: all });

    await expect
      .element(page.getByRole('button', { name: 'Play bed-cam live' }))
      .toBeVisible();
    expect(liveStateOf('bed-cam')).toBeNull();
  });

  it('shows no live status after a camera stops serving', async () => {
    const settings = fakeSettings();
    const all = listingOf(settings.items);
    const { rerender } = await draw(settings);

    await page.getByRole('button', { name: 'Play bed-cam live' }).click();
    await expect.poll(() => liveStateOf('bed-cam')?.textContent).toBe('Live');
    await rerender({
      cameras: all.map((camera) =>
        camera.name === 'bed-cam' ? { ...camera, serving: false } : camera,
      ),
    });

    expect(cardOf('bed-cam')?.textContent).toContain('Not running');
    expect(liveStateOf('bed-cam')).toBeNull();
  });

  it('fits fullscreen controls on a wide display and exits before settings', async () => {
    await page.viewport(1600, 600);
    onTestFinished(async () => {
      if (document.fullscreenElement !== null) await document.exitFullscreen();
      await page.viewport(414, 896);
    });
    await draw();
    const stage = cardOf('bed-cam')?.querySelector<HTMLElement>(
      '[data-part="camera-stage"]',
    );
    if (!stage) throw new Error('Camera stage is missing');
    const fullscreen = stage.querySelector<HTMLButtonElement>(
      'button[aria-label="Full screen"]',
    );
    if (!fullscreen) throw new Error('Full screen control is missing');
    await userEvent.click(fullscreen);
    await expect.poll(() => document.fullscreenElement).toBe(stage);
    await expect.poll(() => stage.classList.contains('flex')).toBe(true);
    const picture = stage.querySelector<HTMLElement>(
      '[data-slot="aspect-ratio"]',
    );
    if (!picture) throw new Error('Camera picture is missing');
    const box = picture.getBoundingClientRect();
    expect(box.top).toBeGreaterThanOrEqual(0);
    expect(box.bottom).toBeLessThanOrEqual(window.innerHeight);
    for (const button of stage.querySelectorAll('button')) {
      const bounds = button.getBoundingClientRect();
      expect(bounds.top).toBeGreaterThanOrEqual(0);
      expect(bounds.bottom).toBeLessThanOrEqual(window.innerHeight);
    }
    await openSettings('bed-cam');
    await expect.poll(() => document.fullscreenElement).toBeNull();
    await expect
      .element(page.getByRole('dialog', { name: 'Camera settings' }))
      .toBeVisible();
  });

  it('offers to play only a camera that has a live view', async () => {
    await draw();

    expect(
      page.getByRole('button', { name: 'Play door-cam live' }).query(),
    ).toBe(null);
  });

  it('stops a live view whose stream does not load, and says so', async () => {
    const pictures = picturesOf;
    await render(PrinterCamerasPanel, {
      props: {
        deviceId: PRINTER,
        printerName: PRINTER_NAME,
        cameras: listingOf([declaration('lone-cam', 'push', {})]),
        loaded: true,
        picturesOf: (row: Camera) => ({
          ...pictures(row),
          live: '/no-such-stream.mjpg',
        }),
        settings: fakeSettings([]),
        pushUrlOf,
      },
    });

    await page.getByRole('button', { name: 'Play lone-cam live' }).click();
    await expect
      .element(
        page.getByText('The camera did not start streaming.', { exact: false }),
      )
      .toBeVisible();
    await expect
      .element(page.getByRole('button', { name: 'Play lone-cam live' }))
      .toBeVisible();
  });

  it('says why the cameras could not be read, in place of a skeleton', async () => {
    await render(PrinterCamerasPanel, {
      props: {
        deviceId: PRINTER,
        printerName: PRINTER_NAME,
        cameras: [],
        loaded: false,
        error: NOT_WRITABLE,
        picturesOf,
        settings: fakeSettings([]),
        pushUrlOf,
      },
    });

    await expect.element(page.getByRole('alert')).toBeVisible();
    expect(page.getByLabelText('Loading cameras').query()).toBe(null);
  });

  it('says a camera offers no picture this page can show', async () => {
    await render(PrinterCamerasPanel, {
      props: {
        deviceId: PRINTER,
        printerName: PRINTER_NAME,
        cameras: listingOf([declaration('lone-cam', 'mjpeg', {})]),
        loaded: true,
        picturesOf: () => ({}),
        settings: fakeSettings([]),
        pushUrlOf,
      },
    });

    await expect
      .element(
        page.getByText('This camera offers no picture this page can show.'),
      )
      .toBeVisible();
  });

  it('draws no picture for a camera that is not running', async () => {
    await draw();

    await expect.element(page.getByText('Not running')).toBeVisible();
    expect(
      page
        .getByRole('img', { name: `The camera buddy3d on ${PRINTER_NAME}` })
        .query(),
    ).toBe(null);
  });

  it('draws the words in place of a picture that does not load', async () => {
    await render(PrinterCamerasPanel, {
      props: {
        deviceId: PRINTER,
        printerName: PRINTER_NAME,
        cameras: listingOf([declaration('lone-cam', 'mjpeg', {})]),
        loaded: true,
        // A push camera with no frame yet answers 204, which an img reads as
        // a failed load.
        picturesOf: () => ({ still: '/no-such-picture.jpg' }),
        settings: fakeSettings([]),
        pushUrlOf,
      },
    });

    await expect
      .poll(() =>
        page
          .getByRole('img', { name: `The camera lone-cam on ${PRINTER_NAME}` })
          .query(),
      )
      .toBe(null);
  });

  it('names each camera its type', async () => {
    await draw();

    await expect.element(page.getByText('Push').first()).toBeVisible();
  });

  it('draws the sections modules add under each picture, not over it', async () => {
    await draw(fakeSettings(), { withFoot: true });

    for (const camera of CAMERAS) {
      const section = page.getByText(`section for ${camera.name}`);
      await expect.element(section).toBeVisible();
      expect(
        section.element().closest('[data-part="camera-stage"]'),
      ).toBeNull();
    }
  });

  it('shows the upload address of a push camera and of no other', async () => {
    await draw();

    await openInfo('bed-cam');
    await expect.poll(() => shownOf('bed-cam')).toContain(pushUrlOf('bed-cam'));
    await expect
      .element(page.getByRole('button', { name: 'Copy Upload address' }))
      .toBeVisible();
    await openInfo('door-cam');
    await expect.poll(() => shownOf('door-cam')).toContain('Stream');
    expect(shownOf('door-cam')).not.toContain('Upload address');
  });

  it('offers the upload address of a generic camera that takes the pictures it is sent', async () => {
    await draw(
      fakeSettings([
        declaration('sent-cam', 'core/generic', {}),
        declaration('fetched-cam', 'core/generic', {
          snapshot_url: 'http://192.168.1.42/snap.jpg',
        }),
      ]),
    );

    await openInfo('sent-cam');
    await expect
      .poll(() => shownOf('sent-cam'))
      .toContain(pushUrlOf('sent-cam'));
    await openInfo('fetched-cam');
    await expect.poll(() => shownOf('fetched-cam')).toContain('Stream');
    expect(shownOf('fetched-cam')).not.toContain('Upload address');
  });

  it('plays an H.264 camera over WebRTC, and says so when it does not start', async () => {
    const offers: string[] = [];
    await draw(fakeSettings(), {
      watch: (_camera: string, offer: string) => {
        offers.push(offer);

        return Promise.reject(new Error('no route'));
      },
    });

    await page.getByRole('button', { name: 'Play shelf-cam live' }).click();

    await expect
      .element(
        page.getByText(
          'The camera did not start streaming. Press play to try again.',
        ),
      )
      .toBeVisible();
    expect(offers).toHaveLength(1);
    expect(offers[0]).toContain('m=video');
    await expect
      .element(page.getByRole('button', { name: 'Play shelf-cam live' }))
      .toBeVisible();
  });

  it('offers no play button for an H.264 camera when nothing can answer the offer', async () => {
    await draw();

    expect(
      page.getByRole('button', { name: 'Play shelf-cam live' }).query(),
    ).toBe(null);
  });

  it("names a module's type by its title, and offers it when adding a camera", async () => {
    const settings = fakeSettings([
      declaration('bed-cam', 'com.github.aux.acme.cams/buddy3d', {}),
    ]);
    await draw(settings);

    await expect
      .element(page.getByText('Buddy3D camera').first())
      .toBeVisible();

    await page.getByRole('button', { name: 'Add camera' }).click();
    await userEvent.fill(page.getByLabelText('Name'), 'door-cam');
    await page.getByRole('radio', { name: 'Buddy3D camera' }).click();
    // A module's type takes no address: its module feeds the camera.
    expect(page.getByLabelText('Snapshot address').query()).toBe(null);
    await page
      .getByRole('dialog')
      .getByRole('button', { name: 'Add camera' })
      .click();

    expect(settings.saved).toEqual([
      {
        name: 'door-cam',
        type: 'com.github.aux.acme.cams/buddy3d',
        printer: PRINTER,
        snapshotUrl: '',
        streamUrl: '',
      },
    ]);
  });

  it("plays a module's own live view of a camera of its type", async () => {
    const view = createRawSnippet((camera: () => Camera) => ({
      render: () => `<p>module view of ${camera().name}</p>`,
    }));
    await render(PrinterCamerasPanel, {
      props: {
        deviceId: PRINTER,
        printerName: PRINTER_NAME,
        cameras: listingOf([
          declaration('bed-cam', 'com.github.aux.acme.cams/buddy3d', {}),
        ]),
        loaded: true,
        picturesOf,
        settings: fakeSettings([]),
        pushUrlOf,
        viewOf: (camera: Camera) =>
          camera.type.startsWith('com.github.aux.acme.cams/')
            ? view
            : undefined,
      },
    });

    expect(page.getByText('module view of bed-cam').query()).toBe(null);
    await page.getByRole('button', { name: 'Play bed-cam live' }).click();
    await expect
      .element(page.getByText('module view of bed-cam'))
      .toBeVisible();
  });

  // A camera just added has sent nothing, so there is nothing to watch yet.
  it("offers no module's live view before the camera sent a picture", async () => {
    const view = createRawSnippet(() => ({ render: () => '<p>view</p>' }));
    await render(PrinterCamerasPanel, {
      props: {
        deviceId: PRINTER,
        printerName: PRINTER_NAME,
        cameras: listingOf([
          declaration('bed-cam', 'com.github.aux.acme.cams/buddy3d', {}),
        ]),
        loaded: true,
        picturesOf: () => ({ still: '/no-such-picture.jpg' }),
        settings: fakeSettings([]),
        pushUrlOf,
        viewOf: () => view,
      },
    });

    await expect
      .element(page.getByText('This camera has sent no picture yet.'))
      .toBeVisible();
    expect(
      page.getByRole('button', { name: 'Play bed-cam live' }).query(),
    ).toBe(null);
    expect(page.getByRole('img').query()).toBe(null);
  });

  it('draws a declared camera the server does not run, so it can be removed', async () => {
    const settings = fakeSettings();
    await draw(settings, {
      cameras: listingOf(settings.items).filter(
        (camera) => camera.name !== 'bed-cam',
      ),
    });

    const card = cardOf('bed-cam');
    expect(card?.textContent).toContain('Not running');
    expect(card?.textContent).toContain('Remove');
  });

  it('drops a still the camera no longer has', async () => {
    const settings = fakeSettings();
    const { rerender } = await draw(settings);
    const name = `The camera bed-cam on ${PRINTER_NAME}`;
    await expect.element(page.getByRole('img', { name })).toBeVisible();

    await rerender({ picturesOf: () => ({ still: '/no-such-picture.jpg' }) });

    await expect.poll(() => page.getByRole('img', { name }).query()).toBe(null);
  });

  it('offers no control to a person who may not declare cameras', async () => {
    await draw(fakeSettings(CAMERAS, { allowed: false }));

    await expect.element(page.getByText('bed-cam')).toBeVisible();
    expect(page.getByRole('button', { name: 'Add camera' }).query()).toBe(null);
    expect(page.getByRole('button', { name: 'Remove camera' }).query()).toBe(
      null,
    );
    await openSettings('shelf-cam');
    expect(page.getByRole('button', { name: 'Save' }).query()).toBe(null);
    expect(page.getByLabelText('Snapshot address').query()).toBe(null);
  });

  it('says there are none, apart from a list not read yet', async () => {
    const { unmount } = await draw(fakeSettings([]));
    await expect.element(page.getByText('No cameras')).toBeVisible();
    await unmount();

    await draw(fakeSettings([]), { loaded: false });
    await expect.element(page.getByLabelText('Loading cameras')).toBeVisible();
    expect(page.getByText('No cameras').query()).toBe(null);
  });

  it('adds a generic camera that watches this printer', async () => {
    const settings = fakeSettings([]);
    await draw(settings);

    await page.getByRole('button', { name: 'Add camera' }).click();
    await userEvent.fill(page.getByLabelText('Name'), 'bed-cam');
    await page
      .getByRole('dialog')
      .getByRole('button', { name: 'Add camera' })
      .click();

    expect(settings.saved).toEqual([
      {
        name: 'bed-cam',
        type: 'generic',
        printer: PRINTER,
        snapshotUrl: '',
        streamUrl: '',
      },
    ]);
  });

  it('fetches snapshots only when chosen and keeps the printer context', async () => {
    const settings = fakeSettings([]);
    await draw(settings);
    await page.getByRole('button', { name: 'Add camera' }).click();
    await expect
      .element(page.getByText(`For ${PRINTER_NAME}`, { exact: true }))
      .toBeVisible();
    expect(page.getByRole('combobox', { name: 'Printer' }).query()).toBe(null);
    expect(page.getByLabelText('Snapshot address').query()).toBe(null);
    await userEvent.fill(page.getByLabelText('Name'), 'front-cam');
    await page
      .getByRole('radio', { name: 'Fetch snapshots from an address' })
      .click();
    const submit = page
      .getByRole('dialog')
      .getByRole('button', { name: 'Add camera' });
    await expect.element(submit).toBeDisabled();
    await userEvent.fill(
      page.getByLabelText('Snapshot address'),
      'http://192.168.1.42/snapshot.jpg',
    );
    await expect.element(submit).toBeEnabled();
    await submit.click();
    expect(settings.saved).toEqual([
      {
        name: 'front-cam',
        type: 'generic',
        printer: PRINTER,
        snapshotUrl: 'http://192.168.1.42/snapshot.jpg',
        streamUrl: '',
      },
    ]);
  });

  it('does not send hidden addresses after changing camera type', async () => {
    const settings = fakeSettings([]);
    await draw(settings);
    await page.getByRole('button', { name: 'Add camera' }).click();
    await userEvent.fill(page.getByLabelText('Name'), 'module-cam');
    await page
      .getByRole('radio', { name: 'Fetch snapshots from an address' })
      .click();
    await userEvent.fill(
      page.getByLabelText('Snapshot address'),
      'http://192.168.1.42/snapshot.jpg',
    );
    await userEvent.fill(
      page.getByLabelText('Live stream (optional)'),
      'rtsp://192.168.1.42/live',
    );
    await page.getByRole('radio', { name: 'Buddy3D camera' }).click();
    expect(page.getByLabelText('Snapshot address').query()).toBe(null);
    expect(page.getByLabelText('Live stream (optional)').query()).toBe(null);
    await expect
      .element(
        page.getByText(
          'After adding the camera, set it up from the controls over its picture.',
        ),
      )
      .toBeVisible();
    await expectNoViolations(document.body);
    await page
      .getByRole('dialog')
      .getByRole('button', { name: 'Add camera' })
      .click();
    expect(settings.saved[0]).toMatchObject({
      snapshotUrl: '',
      streamUrl: '',
      printer: PRINTER,
    });
  });

  it('puts the only add action in the empty state', async () => {
    const { container } = await draw(fakeSettings([]));
    const empty = container.querySelector('[data-slot="empty-state"]');
    expect(empty?.textContent).toContain('Add camera');
    expect(
      container.querySelectorAll('[data-slot="empty-state"] button'),
    ).toHaveLength(1);
    await page.getByRole('button', { name: 'Add camera' }).click();
    await page.getByRole('button', { name: 'Cancel', exact: true }).click();
    await expect
      .element(page.getByRole('button', { name: 'Add camera' }))
      .toHaveFocus();
  });

  it('omits a hidden snapshot in send mode and resets the form after Escape', async () => {
    const settings = fakeSettings([]);
    await draw(settings);
    const add = page.getByRole('button', { name: 'Add camera', exact: true });
    await add.click();
    await userEvent.fill(page.getByLabelText('Name'), 'send-cam');
    await page
      .getByRole('radio', { name: 'Fetch snapshots from an address' })
      .click();
    await userEvent.fill(
      page.getByLabelText('Snapshot address'),
      'http://192.168.1.42/snapshot.jpg',
    );
    await userEvent.fill(
      page.getByLabelText('Live stream (optional)'),
      'rtsp://192.168.1.42/live',
    );
    await page
      .getByRole('radio', { name: 'Camera sends snapshots to this server.' })
      .click();
    await expectNoViolations(document.body);
    await page
      .getByRole('dialog')
      .getByRole('button', { name: 'Add camera', exact: true })
      .click();
    expect(settings.saved[0]).toEqual({
      name: 'send-cam',
      type: 'generic',
      printer: PRINTER,
      snapshotUrl: '',
      streamUrl: 'rtsp://192.168.1.42/live',
    });
    await expect.poll(() => page.getByRole('dialog').query()).toBe(null);
    await add.click();
    await expect.element(page.getByLabelText('Name')).toHaveValue('');
    expect(page.getByLabelText('Snapshot address').query()).toBe(null);
    await userEvent.keyboard('{Escape}');
    await expect
      .poll(() => document.activeElement?.textContent.trim())
      .toBe('Add camera');
  });

  it('refuses a name the server would refuse, and one already taken', async () => {
    const settings = fakeSettings();
    await draw(settings);

    await page.getByRole('button', { name: 'Add camera' }).click();
    const submit = page
      .getByRole('dialog')
      .getByRole('button', { name: 'Add camera' });

    await userEvent.fill(page.getByLabelText('Name'), 'Bed Cam');
    await expect
      .element(
        page.getByText(
          'Use lowercase letters, digits and dashes, and start and end with a letter or digit.',
          { exact: true },
        ),
      )
      .toBeVisible();
    await expect.element(submit).toBeDisabled();

    await userEvent.fill(page.getByLabelText('Name'), 'bed-cam');
    await expect
      .element(page.getByText('A camera already has this name.'))
      .toBeVisible();
    await expect.element(submit).toBeDisabled();
    expect(settings.saved).toEqual([]);
  });

  it('removes a camera only once the person confirms', async () => {
    const settings = fakeSettings([declaration('bed-cam', 'push', {})]);
    await draw(settings);

    await page.getByRole('button', { name: 'Remove camera' }).click();
    expect(settings.removed).toEqual([]);
    await page
      .getByRole('alertdialog')
      .getByRole('button', { name: 'Remove' })
      .click();

    expect(settings.removed).toEqual(['bed-cam']);
  });

  it('changes a camera through its settings panel', async () => {
    const settings = fakeSettings([
      declaration('sent-cam', 'core/generic', {}),
    ]);
    await draw(settings);
    await openSettings('sent-cam');

    const save = page.getByRole('button', { name: 'Save' });
    await expect.element(save).toBeDisabled();
    await userEvent.fill(
      page.getByLabelText('Snapshot address'),
      'http://192.168.1.42/snap.jpg',
    );
    await save.click();

    expect(settings.saved).toEqual([
      {
        name: 'sent-cam',
        type: 'core/generic',
        printer: PRINTER,
        snapshotUrl: 'http://192.168.1.42/snap.jpg',
        streamUrl: '',
        rotation: 0,
      },
    ]);
  });

  it('turns the picture of a module camera, which has no addresses', async () => {
    const settings = fakeSettings([
      declaration('sent-cam', 'acme/eye', { rotation: 180 }),
    ]);
    await draw(settings);
    await openSettings('sent-cam');

    await expect
      .element(page.getByLabelText('Snapshot address'))
      .not.toBeInTheDocument();
    await expect
      .element(page.getByRole('radio', { name: '180°' }))
      .toBeChecked();
    await page.getByRole('radio', { name: '90°' }).click();
    await page.getByRole('button', { name: 'Save' }).click();

    expect(settings.saved).toEqual([
      expect.objectContaining({ name: 'sent-cam', rotation: 90 }),
    ]);
  });

  it('holds every control while a change is on its way', async () => {
    await draw(fakeSettings(CAMERAS, { pending: 'save' }));

    await expect
      .element(page.getByRole('button', { name: 'Add camera' }))
      .toBeDisabled();
    await expect
      .element(page.getByRole('button', { name: 'Remove camera' }).first())
      .toBeDisabled();
    await openSettings('door-cam');
    await expect
      .element(page.getByRole('button', { name: 'Save' }))
      .toBeDisabled();
    await expect
      .element(page.getByLabelText('Snapshot address'))
      .toBeDisabled();
    await expect.element(page.getByLabelText('Stream address')).toBeDisabled();
  });

  it('has no accessibility violations', async () => {
    const { container } = await draw();

    await expect.element(page.getByText('bed-cam')).toBeVisible();
    await expectNoViolations(container);
  });
});

it('focuses the camera selected by the application route', async () => {
  await draw(fakeSettings(), { selectedCamera: 'door-cam' });
  await expect.poll(() => document.activeElement?.id).toBe('camera-door-cam');
});
