import { createRawSnippet } from 'svelte';
import { describe, expect, it, onTestFinished, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import type { Camera } from '../../data';
import CameraStage from './camera-stage.svelte';
import { cameraTools } from './camera-tools.svelte';
import { listingOf, picturesOf, PRINTER } from './cameras.fixtures';
import { expectNoViolations } from '../../test/axe';

const camera = listingOf()[0]!;
const props = {
  camera,
  pictures: picturesOf(camera),
  alt: camera.name,
  overview: true,
  declared: undefined,
  deviceId: PRINTER,
  writable: false,
  busy: false,
  onSave: () => undefined,
};

// A WebRTC connection that answers at once and hands over a moving picture,
// so the video element reports that it plays.
class FakeConnection extends EventTarget {
  iceGatheringState = 'complete';
  localDescription = { sdp: 'v=0' };
  addTransceiver = (): void => undefined;
  createOffer = (): Promise<{ type: string; sdp: string }> =>
    Promise.resolve({ type: 'offer', sdp: 'v=0' });
  setLocalDescription = (): Promise<void> => Promise.resolve();
  setRemoteDescription = (): Promise<void> => {
    const canvas = document.createElement('canvas');
    canvas.getContext('2d')?.fillRect(0, 0, 8, 8);
    this.dispatchEvent(
      Object.assign(new Event('track'), {
        streams: [canvas.captureStream()],
      }),
    );

    return Promise.resolve();
  };
  close = (): void => undefined;
}

describe('camera overview workspace', () => {
  it('keeps advanced settings out of the overview and offers its detail action', async () => {
    let opened = 0;
    const { container } = await render(CameraStage, {
      props: {
        ...props,
        onOpenDetail: () => {
          opened++;
        },
      },
    });
    expect(
      container.querySelector('[data-camera-generic-settings]'),
    ).toBeNull();
    await page.getByRole('button', { name: 'Open camera details' }).click();
    expect(opened).toBe(1);
    await expectNoViolations(container);
  });

  it('opens complete settings in fullscreen and returns playing state and focus', async () => {
    await render(CameraStage, { props });
    await page.getByRole('button', { name: 'Play bed-cam live' }).click();
    await page
      .getByRole('button', { name: 'Full screen', exact: true })
      .click();
    const dialog = page.getByRole('dialog', { name: 'bed-cam' });
    await expect.element(dialog).toBeVisible();
    await expect
      .element(dialog.getByRole('button', { name: 'Stop bed-cam' }))
      .toBeVisible();
    await dialog.getByRole('button', { name: 'Camera settings' }).click();
    await expect
      .element(page.getByRole('dialog', { name: 'Camera settings' }))
      .toBeVisible();
    await userEvent.keyboard('{Escape}');
    await expect.element(dialog).toBeVisible();
    await userEvent.keyboard('{Escape}');
    await expect.element(dialog).not.toBeInTheDocument();
    await expect
      .element(page.getByRole('button', { name: 'Stop bed-cam' }))
      .toBeVisible();
    await expect
      .element(page.getByRole('button', { name: 'Full screen', exact: true }))
      .toHaveFocus();
  });
});

it('keeps the bottom of settings reachable in a narrow fullscreen workspace', async () => {
  await page.viewport(320, 568);
  onTestFinished(() => page.viewport(414, 896));
  await render(CameraStage, { props });
  await page.getByRole('button', { name: 'Full screen', exact: true }).click();
  const workspace = page
    .getByRole('dialog', { name: 'bed-cam', exact: true })
    .element();
  await page.getByRole('button', { name: 'Camera settings' }).click();
  const panel = page.getByRole('dialog', { name: 'Camera settings' }).element();
  workspace.scrollTop = workspace.scrollHeight;
  await expect
    .poll(() => panel.getBoundingClientRect().bottom)
    .toBeLessThanOrEqual(innerHeight + 1);
  await userEvent.keyboard('{Escape}');
  await userEvent.keyboard('{Escape}');
  await expect
    .element(page.getByRole('button', { name: 'Full screen', exact: true }))
    .toHaveFocus();
});

it('opens camera problems and restores focus on Escape', async () => {
  await render(CameraStage, {
    props: { ...props, camera: { ...camera, serving: false } },
  });
  const trigger = page.getByRole('button', { name: 'Camera problems · error' });
  await expect.element(trigger).toBeVisible();
  await trigger.click();
  await expect
    .element(
      page.getByRole('listitem').filter({ hasText: 'Camera unavailable' }),
    )
    .toBeVisible();
  await expectNoViolations(document.body);
  await userEvent.keyboard('{Escape}');
  await expect
    .element(
      page.getByRole('listitem').filter({ hasText: 'Camera unavailable' }),
    )
    .not.toBeInTheDocument();
  await expect.element(trigger).toHaveFocus();
});

describe('camera keys', () => {
  const second = { ...camera, name: 'rear-cam' };

  it('expands with F and plays with Space on the only camera that takes keys', async () => {
    await render(CameraStage, { props: { ...props, shortcuts: true } });
    await expect
      .element(page.getByRole('button', { name: 'Play bed-cam live' }))
      .toBeVisible();

    await userEvent.keyboard(' ');
    await expect
      .element(page.getByRole('button', { name: 'Stop bed-cam' }))
      .toBeVisible();

    await userEvent.keyboard('f');
    const dialog = page.getByRole('dialog', { name: 'bed-cam' });
    await expect.element(dialog).toBeVisible();
    await userEvent.keyboard(' ');
    await expect
      .element(dialog.getByRole('button', { name: 'Play bed-cam live' }))
      .toBeVisible();
    await userEvent.keyboard('f');
    await expect.element(dialog).not.toBeInTheDocument();
  });

  it('enters and leaves the browser full screen with F on a printer page', async () => {
    await render(CameraStage, {
      props: { ...props, overview: false, shortcuts: true },
    });
    await expect
      .element(page.getByRole('button', { name: 'Full screen', exact: true }))
      .toBeVisible();

    await userEvent.keyboard('f');
    await expect
      .poll(() => document.fullscreenElement?.getAttribute('data-part'))
      .toBe('camera-stage');
    await userEvent.keyboard('f');
    await expect.poll(() => document.fullscreenElement).toBe(null);
  });

  it('leaves the keys alone on a camera that does not take them', async () => {
    await render(CameraStage, { props });
    await userEvent.keyboard('f');
    expect(page.getByRole('dialog').elements()).toEqual([]);
  });

  it('leaves the keys to a text field', async () => {
    await render(CameraStage, { props: { ...props, shortcuts: true } });
    const field = document.createElement('input');
    field.setAttribute('aria-label', 'Note');
    document.body.append(field);
    onTestFinished(() => {
      field.remove();
    });
    field.focus();

    await userEvent.keyboard('f ');
    expect(page.getByRole('dialog').elements()).toEqual([]);
    expect(field.value).toBe('f ');
  });

  it('acts on the camera under the pointer when there are two', async () => {
    await render(CameraStage, { props: { ...props, shortcuts: true } });
    await render(CameraStage, {
      props: {
        ...props,
        shortcuts: true,
        camera: second,
        pictures: picturesOf(second),
        alt: second.name,
      },
    });
    await page.getByRole('img', { name: second.name }).hover();

    await userEvent.keyboard(' ');
    await expect
      .element(page.getByRole('button', { name: `Stop ${second.name}` }))
      .toBeVisible();
    await expect
      .element(page.getByRole('button', { name: 'Play bed-cam live' }))
      .toBeVisible();
  });
});

describe('a camera whose live view works', () => {
  const stillThatFails = {
    ...props,
    pictures: { ...picturesOf(camera), still: '/no-such-picture.jpg' },
  };
  const problems = () =>
    document.querySelector('[data-part="camera-problems"]');

  it('reports no picture problem while the live view plays, and again once it stops', async () => {
    await render(CameraStage, { props: stillThatFails });
    await expect.poll(problems).not.toBeNull();

    await page.getByRole('button', { name: 'Play bed-cam live' }).click();
    await expect.element(page.getByRole('status')).toHaveTextContent('Live');
    expect(problems()).toBeNull();

    await page.getByRole('button', { name: 'Stop bed-cam' }).click();
    await expect.poll(problems).not.toBeNull();
  });

  it('reports no picture problem while a WebRTC live view plays', async () => {
    vi.stubGlobal('RTCPeerConnection', FakeConnection);
    onTestFinished(() => {
      vi.unstubAllGlobals();
    });
    const shelf = listingOf().find((row) => row.name === 'shelf-cam')!;
    await render(CameraStage, {
      props: {
        ...props,
        camera: shelf,
        pictures: { still: '/no-such-picture.jpg', live: undefined },
        watch: () => Promise.resolve('v=0'),
      },
    });
    await expect.poll(problems).not.toBeNull();

    await page.getByRole('button', { name: 'Play shelf-cam live' }).click();
    await expect.element(page.getByRole('status')).toHaveTextContent('Live');
    expect(problems()).toBeNull();

    await page.getByRole('button', { name: 'Stop shelf-cam' }).click();
    await expect.poll(problems).not.toBeNull();
  });

  it('still reports what a module says about its camera while the live view plays', async () => {
    const overlay = createRawSnippet((camera: () => Camera) => ({
      render: () => '<span></span>',
      setup: () => {
        const tools = cameraTools();
        if (!tools) throw new Error('Camera tools are missing');
        tools.problemSource = () => [
          {
            id: 'lens',
            severity: 'warning',
            message: `${camera().name} lens needs cleaning.`,
          },
        ];

        return () => {
          tools.problemSource = undefined;
        };
      },
    }));
    await render(CameraStage, { props: { ...stillThatFails, overlay } });
    // The module's warning is there from the start. The failed still raises it
    // to an error once the picture check has answered.
    await expect
      .element(page.getByRole('button', { name: 'Camera problems · error' }))
      .toBeVisible();

    await page.getByRole('button', { name: 'Play bed-cam live' }).click();
    await expect.element(page.getByRole('status')).toHaveTextContent('Live');
    await page
      .getByRole('button', { name: 'Camera problems · warning' })
      .click();
    await expect
      .element(
        page
          .getByRole('listitem')
          .filter({ hasText: 'bed-cam lens needs cleaning.' }),
      )
      .toBeVisible();
    expect(page.getByText('Camera image could not be loaded.').query()).toBe(
      null,
    );
  });

  const cornerOf = async (): Promise<{
    label: DOMRect;
    stage: DOMRect;
  }> => {
    await render(CameraStage, { props });
    await page.getByRole('button', { name: 'Play bed-cam live' }).click();
    await expect.element(page.getByRole('status')).toHaveTextContent('Live');
    const label = document.querySelector('[data-part="camera-live-state"]');
    const stage = document.querySelector('[data-camera-overview]');
    if (!label || !stage) throw new Error('Camera stage is missing');

    return {
      label: label.getBoundingClientRect(),
      stage: stage.getBoundingClientRect(),
    };
  };

  it('keeps the live status in the start corner, off the middle of the picture', async () => {
    const { label, stage } = await cornerOf();

    expect(label.left - stage.left).toBeLessThan(24);
    expect(label.top - stage.top).toBeLessThan(24);
    const middle = {
      x: stage.left + stage.width / 2,
      y: stage.top + stage.height / 2,
    };
    const covers =
      label.left <= middle.x &&
      middle.x <= label.right &&
      label.top <= middle.y &&
      middle.y <= label.bottom;
    expect(covers).toBe(false);
  });

  it('keeps the live status in the right corner in a right-to-left page', async () => {
    document.documentElement.dir = 'rtl';
    onTestFinished(() => {
      document.documentElement.removeAttribute('dir');
    });
    const { label, stage } = await cornerOf();

    expect(stage.right - label.right).toBeLessThan(24);
    expect(label.top - stage.top).toBeLessThan(24);
  });
});

it('turns the picture by a quarter and still fills the frame', async () => {
  const { container } = await render(CameraStage, {
    props: { ...props, camera: { ...camera, rotation: 90 } },
  });
  const frame = container.querySelector('[data-slot="aspect-ratio"]')!;
  const turned = container.querySelector<HTMLElement>(
    '[data-part="camera-turn"]',
  )!;

  expect(getComputedStyle(turned).rotate).toBe('90deg');
  const outer = frame.getBoundingClientRect();
  const inner = turned.getBoundingClientRect();
  expect(inner.width).toBeCloseTo(outer.width, 0);
  expect(inner.height).toBeCloseTo(outer.height, 0);
  expect(inner.left).toBeCloseTo(outer.left, 0);
  expect(inner.top).toBeCloseTo(outer.top, 0);
});
