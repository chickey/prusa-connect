import { expect, it, onTestFinished } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { createRawSnippet } from 'svelte';
import type { CameraFeed } from '../../printer-cameras/types';
import { CameraFrames } from '../cameras.svelte';
import { dashboardContextOver, fakeCore } from '../fixtures';
import TileStory from '../tile-story.svelte';
import CameraTile from './camera-tile.svelte';
import { listingOf, picturesOf } from '../../printer-cameras/cameras.fixtures';

const camera = listingOf()[0]!;
const contextFor = (
  serving = true,
  still = picturesOf(camera).still,
  stillIsEmpty: () => Promise<boolean> = () => Promise.resolve(false),
) => {
  const { context } = dashboardContextOver(fakeCore().client);
  return {
    ...context,
    cameras: new CameraFrames({
      items: [{ ...camera, serving }],
      loaded: true,
      loading: false,
      error: undefined,
      load: () => Promise.resolve(),
      listen: () => () => undefined,
      stillUrl: () => still,
      stillIsEmpty,
      streamUrl: () => picturesOf(camera).live ?? '',
      watch: () => Promise.resolve(''),
    }),
  };
};

it('keeps playback when the dashboard camera opens and closes its workspace', async () => {
  const { container } = await render(TileStory, {
    props: {
      context: contextFor(),
      tile: CameraTile,
      type: 'camera',
      config: { camera: camera.name },
    },
  });
  const panel = container.querySelector('[data-slot="tile-panel"]')!;
  const stage = container.querySelector('[data-part="camera-stage"]')!;
  const panelBox = panel.getBoundingClientRect();
  const stageBox = stage.getBoundingClientRect();
  expect(stageBox.width).toBeGreaterThan(0);
  expect(stageBox.bottom).toBeLessThanOrEqual(panelBox.bottom + 1);
  expect(stageBox.right).toBeLessThanOrEqual(panelBox.right + 1);
  await page.getByRole('button', { name: 'Play bed-cam live' }).click();
  await page.getByRole('button', { name: 'Full screen', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: camera.name, exact: true });
  await expect
    .element(dialog.getByRole('button', { name: 'Stop bed-cam' }))
    .toBeVisible();
  await userEvent.keyboard('{Escape}');
  await expect.element(dialog).not.toBeInTheDocument();
  await expect
    .element(page.getByRole('button', { name: 'Stop bed-cam' }))
    .toBeVisible();
  await expect
    .element(page.getByRole('button', { name: 'Full screen', exact: true }))
    .toHaveFocus();
});

it('shows the shared problem indicator for an offline dashboard camera', async () => {
  await render(TileStory, {
    props: {
      context: contextFor(false),
      tile: CameraTile,
      type: 'camera',
      config: { camera: camera.name },
    },
  });
  await page.getByRole('button', { name: 'Camera problems · error' }).click();
  await expect
    .element(page.getByText('Camera unavailable', { exact: false }))
    .toBeVisible();
});

// A camera that has a stream and no still source has no still to show, and
// the server says so with 204. An img reads that as a failed load, but it is
// not a fault of the camera.
const STILL = '/no-still-for-this-camera.jpg';
const drawWithStill = (stillIsEmpty: () => Promise<boolean>) =>
  render(TileStory, {
    props: {
      context: contextFor(true, STILL, stillIsEmpty),
      tile: CameraTile,
      type: 'camera',
      config: { camera: camera.name },
    },
  });

it('raises no problem for a still the camera has none of yet', async () => {
  let asked = 0;
  let answered = false;
  await drawWithStill(() => {
    asked += 1;

    return Promise.resolve(true).finally(() => {
      answered = true;
    });
  });

  await expect
    .element(page.getByText('This camera has sent no picture yet.'))
    .toBeVisible();
  // The tile asked, and has had the answer; a macrotask later every reaction
  // to it has run.
  await expect.poll(() => answered).toBe(true);
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(asked).toBe(1);
  expect(
    page.getByRole('button', { name: 'Camera problems · error' }).query(),
  ).toBe(null);
});

it('still reports a still that fails to load', async () => {
  await drawWithStill(() => Promise.resolve(false));

  await page.getByRole('button', { name: 'Camera problems · error' }).click();
  await expect
    .element(
      page.getByText('Camera image could not be loaded.', { exact: false }),
    )
    .toBeVisible();
});

it('hands the selected camera feed to the application workspace', async () => {
  const context = contextFor();
  const cameraWorkspace = createRawSnippet<[CameraFeed]>((feed) => ({
    render: () =>
      `<p data-workspace-camera="${feed().camera.name}">Application camera controls</p>`,
  }));
  const { container } = await render(TileStory, {
    props: {
      context: { ...context, cameraWorkspace },
      tile: CameraTile,
      type: 'camera',
      config: { camera: camera.name },
    },
  });
  expect(
    container
      .querySelector('[data-workspace-camera]')
      ?.getAttribute('data-workspace-camera'),
  ).toBe(camera.name);
  await expect
    .element(page.getByText('Application camera controls'))
    .toBeVisible();
});

it('anchors the bottom controls inside a wide, short dashboard camera', async () => {
  await page.viewport(1200, 600);
  onTestFinished(() => page.viewport(414, 896));
  const { container } = await render(TileStory, {
    props: {
      context: contextFor(),
      tile: CameraTile,
      type: 'camera',
      config: { camera: camera.name },
    },
  });
  const panel = container.querySelector<HTMLElement>(
    '[data-slot="tile-panel"]',
  )!;
  const tile = panel.parentElement!;
  const stage = container.querySelector<HTMLElement>('[data-camera-overview]')!;
  const dock = container.querySelector<HTMLElement>('[data-camera-dock]')!;
  for (const width of [600, 960]) {
    tile.style.inlineSize = `${String(width)}px`;
    tile.style.blockSize = '260px';
    await expect
      .poll(() =>
        Math.abs(
          stage.getBoundingClientRect().bottom -
            panel.getBoundingClientRect().bottom,
        ),
      )
      .toBeLessThan(1);
    const bounds = stage.getBoundingClientRect();
    const controls = dock.getBoundingClientRect();
    expect(bounds.width).toBeGreaterThan(500);
    expect(controls.top).toBeGreaterThanOrEqual(bounds.top);
    expect(controls.bottom).toBeLessThanOrEqual(bounds.bottom);
    expect(
      dock.closest('.dashboard-camera-viewport')?.scrollHeight,
    ).toBeLessThanOrEqual(Math.ceil(bounds.height));
  }
  await page.getByRole('button', { name: 'Play bed-cam live' }).click();
  await expect
    .element(page.getByRole('button', { name: 'Stop bed-cam' }))
    .toBeVisible();
  await expect
    .poll(() => {
      const image = stage.querySelector('img');
      return image === null ? undefined : getComputedStyle(image).objectFit;
    })
    .toBe('cover');
});
