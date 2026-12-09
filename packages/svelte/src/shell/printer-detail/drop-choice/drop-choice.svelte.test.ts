import { describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import type { PrintTarget } from '../../print-picker';
import DropChoice from './drop-choice.svelte';
import type { DropChoiceProps } from './types';

const free: PrintTarget = {
  id: 'p1',
  model: 'MK4',
  name: 'MK4',
  ready: true,
  reasonKey: undefined,
  reasonStates: undefined,
  state: 'IDLE',
};

const props = (over: Partial<DropChoiceProps> = {}): DropChoiceProps => ({
  names: ['bracket.bgcode'],
  printer: 'MK4',
  printTarget: free,
  onConfirm: vi.fn(),
  onCancel: vi.fn(),
  ...over,
});

describe('DropChoice', () => {
  it('starts on Print now for one file on a printer that can start it', async () => {
    const onConfirm = vi.fn();
    await render(DropChoice, { props: props({ onConfirm }) });

    await expect.element(page.getByText('Send to MK4')).toBeVisible();
    await expect
      .element(page.getByRole('radio', { name: /Print now/u }))
      .toBeChecked();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(0, undefined);
  });

  it('offers to flash the one firmware image among other files', async () => {
    const onFlash = vi.fn();
    await render(DropChoice, {
      props: props({
        names: ['a.bgcode', 'MK4S_8.0.0.bbf', 'b.bgcode'],
        onFlash,
      }),
    });

    await page
      .getByRole('radio', { name: /Flash firmware, copy the rest/u })
      .click();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onFlash).toHaveBeenCalledExactlyOnceWith(1);
  });

  it('starts a firmware image among other files on the copy, not the flash', async () => {
    await render(DropChoice, {
      props: props({
        names: ['a.stl', 'MK4S_8.0.0.bbf'],
        printTarget: undefined,
        onFlash: vi.fn(),
      }),
    });

    await expect
      .element(page.getByRole('radio', { name: /Only copy/u }))
      .toBeChecked();
    await expect
      .element(
        page.getByRole('radio', { name: /Flash firmware, copy the rest/u }),
      )
      .toBeEnabled();
  });

  it('offers no flash for two firmware images', async () => {
    await render(DropChoice, {
      props: props({
        names: ['a.bbf', 'b.bbf', 'c.bgcode'],
        onFlash: vi.fn(),
      }),
    });

    await expect
      .element(page.getByRole('radio', { name: /Print one of them/u }))
      .toBeVisible();
    expect(
      page.getByRole('radio', { name: /Flash firmware/u }).elements(),
    ).toHaveLength(0);
  });

  it('offers the action a module runs on a landed file as a choice', async () => {
    const onConfirm = vi.fn();
    const action = {
      namespace: 'simple-queue',
      id: 'queue',
      title: 'Add to queue',
    };
    await render(DropChoice, {
      props: props({ onConfirm, actions: [action] }),
    });

    await page.getByRole('radio', { name: /Add to queue/u }).click();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(undefined, action);
  });

  it('copies only when the person picks it', async () => {
    const onConfirm = vi.fn();
    await render(DropChoice, { props: props({ onConfirm }) });

    await page.getByRole('radio', { name: /Only copy to printer/u }).click();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(undefined, undefined);
  });

  it('does not copy a file picked to print when the printer stops being able to', async () => {
    const onConfirm = vi.fn();
    const screen = await render(DropChoice, {
      props: props({ onConfirm }),
    });

    await page.getByRole('radio', { name: /Print now/u }).click();
    await screen.rerender({ printTarget: { ...free, ready: false } });
    await expect
      .element(page.getByRole('button', { name: 'Confirm' }))
      .toBeDisabled();
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it('only copies to a printer that is printing, and says why', async () => {
    const onConfirm = vi.fn();
    await render(DropChoice, {
      props: props({
        onConfirm,
        printTarget: {
          ...free,
          ready: false,
          reasonKey: 'printPicker.reason.state.PRINTING',
          state: 'PRINTING',
        },
      }),
    });

    await expect
      .element(page.getByRole('radio', { name: /Print now/u }))
      .toBeDisabled();
    await expect
      .element(page.getByRole('radio', { name: /Only copy to printer/u }))
      .toBeChecked();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(undefined, undefined);
  });

  it('says how many files in the title, and lists them one a line', async () => {
    await render(DropChoice, {
      props: props({ names: ['a.bgcode', 'b.bgcode', 'c.bgcode'] }),
    });

    await expect
      .element(page.getByRole('heading', { name: /^Send 3 files to / }))
      .toBeVisible();
    expect(
      page
        .getByRole('listitem')
        .elements()
        .map((one) => one.textContent),
    ).toEqual(['a.bgcode', 'b.bgcode', 'c.bgcode']);
  });

  it('prints the first of several files dropped, and copies the rest', async () => {
    const onConfirm = vi.fn();
    await render(DropChoice, {
      props: props({ names: ['a.bgcode', 'b.bgcode'], onConfirm }),
    });

    await expect
      .element(
        page.getByRole('radio', { name: /Print one of them, copy the rest/u }),
      )
      .toBeChecked();
    await expect
      .element(page.getByRole('combobox', { name: 'The file to print' }))
      .toHaveTextContent('a.bgcode');

    await page.getByRole('button', { name: 'Confirm' }).click();
    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(0, undefined);
  });

  it('only asks to copy a firmware image, with nothing to pick', async () => {
    const onConfirm = vi.fn();
    await render(DropChoice, {
      props: props({ names: ['COREONE_firmware_8.0.2.bbf'], onConfirm }),
    });

    await expect
      .element(page.getByText('COREONE_firmware_8.0.2.bbf'))
      .toBeVisible();
    expect(page.getByRole('radio').elements()).toHaveLength(0);
    await expect
      .element(page.getByText(/not printed/u))
      .not.toBeInTheDocument();
    await page.getByRole('button', { name: 'Copy to printer' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(undefined, undefined);
  });

  it('lets a firmware image be copied or given to a module', async () => {
    const action = {
      namespace: 'simple-queue',
      id: 'queue',
      title: 'Add to queue',
    };
    await render(DropChoice, {
      props: props({ names: ['firmware.bbf'], actions: [action] }),
    });

    await expect
      .element(page.getByRole('radio', { name: /^Copy to printer/u }))
      .toBeChecked();
    await expect
      .element(page.getByRole('radio', { name: /Add to queue/u }))
      .toBeVisible();
    await expect
      .element(page.getByRole('radio', { name: /Print/u }))
      .not.toBeInTheDocument();
  });

  it('starts on Flash for one firmware image on a printer that can flash', async () => {
    const onConfirm = vi.fn();
    const onFlash = vi.fn();
    await render(DropChoice, {
      props: props({ names: ['firmware.bbf'], onConfirm, onFlash }),
    });

    await expect
      .element(page.getByRole('radio', { name: /Flash firmware/u }))
      .toBeChecked();
    await expect
      .element(
        page.getByText('The file is copied to the printer and not flashed.'),
      )
      .toBeVisible();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onFlash).toHaveBeenCalledOnce();
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it('copies a firmware image when the person picks the copy', async () => {
    const onConfirm = vi.fn();
    const onFlash = vi.fn();
    await render(DropChoice, {
      props: props({ names: ['firmware.bbf'], onConfirm, onFlash }),
    });

    await page.getByRole('radio', { name: /Only copy to printer/u }).click();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(undefined, undefined);
    expect(onFlash).not.toHaveBeenCalled();
  });

  it('offers no flash of several images or on a printer that cannot flash', async () => {
    const onFlash = vi.fn();
    const screen = await render(DropChoice, {
      props: props({ names: ['a.bbf', 'b.bbf'], onFlash }),
    });

    await expect
      .element(page.getByRole('button', { name: 'Copy to printer' }))
      .toBeVisible();
    expect(page.getByRole('radio').elements()).toHaveLength(0);

    await screen.rerender({ names: ['a.bbf', 'b.bbf', 'bracket.bgcode'] });
    await expect
      .element(page.getByRole('radio', { name: /Flash/u }))
      .not.toBeInTheDocument();

    await screen.rerender({ names: undefined });
    await screen.rerender({ names: ['a.bbf'], onFlash: undefined });
    await expect
      .element(page.getByRole('button', { name: 'Copy to printer' }))
      .toBeVisible();
    expect(page.getByRole('radio').elements()).toHaveLength(0);
  });

  it('does not copy a firmware picked to flash when the printer stops being able to', async () => {
    const onConfirm = vi.fn();
    const onFlash = vi.fn();
    const screen = await render(DropChoice, {
      props: props({ names: ['firmware.bbf'], onConfirm, onFlash }),
    });

    await page.getByRole('radio', { name: /Flash firmware/u }).click();
    await screen.rerender({ onFlash: undefined });
    await expect
      .element(page.getByRole('radio', { name: /Flash firmware/u }))
      .toBeDisabled();
    await expect
      .element(page.getByText('The printer cannot flash firmware now.'))
      .toBeVisible();
    await expect
      .element(page.getByRole('button', { name: 'Confirm' }))
      .toBeDisabled();
    expect(onFlash).not.toHaveBeenCalled();

    // Flash stays in sight, greyed, so the choices do not move under the
    // person who picks the copy.
    await page.getByRole('radio', { name: /Only copy to printer/u }).click();
    await expect
      .element(page.getByRole('radio', { name: /Flash firmware/u }))
      .toBeInTheDocument();
    await page.getByRole('button', { name: 'Confirm' }).click();
    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(undefined, undefined);
    expect(onFlash).not.toHaveBeenCalled();
  });

  it('offers only the print files of several to print', async () => {
    const onConfirm = vi.fn();
    await render(DropChoice, {
      props: props({
        names: ['firmware.bbf', 'a.bgcode', 'b.gcode'],
        onConfirm,
      }),
    });

    await expect
      .element(page.getByRole('combobox', { name: 'The file to print' }))
      .toHaveTextContent('a.bgcode');
    await page.getByRole('combobox', { name: 'The file to print' }).click();
    await expect
      .poll(() =>
        page
          .getByRole('option')
          .elements()
          .map((one) => one.textContent.trim()),
      )
      .toEqual(['a.bgcode', 'b.gcode']);
    await page.getByRole('option', { name: 'a.bgcode' }).click();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(1, undefined);
  });

  it('prints the file the person picks of several', async () => {
    const onConfirm = vi.fn();
    await render(DropChoice, {
      props: props({ names: ['a.bgcode', 'b.bgcode'], onConfirm }),
    });

    await page.getByRole('combobox', { name: 'The file to print' }).click();
    await page.getByRole('option', { name: 'b.bgcode' }).click();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(1, undefined);
  });

  it('tells two files of the same name apart by their place', async () => {
    const onConfirm = vi.fn();
    await render(DropChoice, {
      props: props({ names: ['part.bgcode', 'part.bgcode'], onConfirm }),
    });

    await page.getByRole('combobox', { name: 'The file to print' }).click();
    await page.getByRole('option').nth(1).click();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(1, undefined);
  });

  it('copies several files when the person picks it, and greys out the file to print', async () => {
    const onConfirm = vi.fn();
    await render(DropChoice, {
      props: props({ names: ['a.bgcode', 'b.bgcode'], onConfirm }),
    });

    await page.getByRole('radio', { name: /Only copy to printer/u }).click();
    await expect
      .element(page.getByRole('combobox', { name: 'The file to print' }))
      .toBeDisabled();
    await page.getByRole('button', { name: 'Confirm' }).click();

    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(undefined, undefined);
  });

  it('sends nothing when it is cancelled', async () => {
    const onCancel = vi.fn();
    const onConfirm = vi.fn();
    await render(DropChoice, { props: props({ onCancel, onConfirm }) });

    await page.getByRole('button', { name: 'Cancel' }).click();

    expect(onCancel).toHaveBeenCalled();
    expect(onConfirm).not.toHaveBeenCalled();
  });
});
