// The home choice on the Appearance page, on a server with and without
// dashboards (ADR-20261008-sww), the language, and the choices the page
// offers.
import { describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import { Preferences } from '../../data';
import type { LocaleTag } from '../../i18n';
import SettingsAppearanceScreen from './settings-appearance-screen.svelte';
import type { LanguageSource } from './types';

describe('the look', () => {
  it('offers a theme and a text size and no skin', async () => {
    await render(SettingsAppearanceScreen, {
      props: { home: new Preferences(null) },
    });

    const themes = page.getByRole('group', { name: 'Theme' });
    for (const name of ['System', 'Light', 'Dark'])
      await expect.element(themes.getByText(name)).toBeVisible();
    const sizes = page.getByRole('group', { name: 'Text size' });
    for (const name of ['Small', 'Normal', 'Large'])
      await expect.element(sizes.getByText(name)).toBeVisible();
    await expect.element(page.getByLabelText('Skin')).not.toBeInTheDocument();
  });
});

describe('the home choice', () => {
  it('offers the dashboard where the server keeps dashboards', async () => {
    await render(SettingsAppearanceScreen, {
      props: { home: new Preferences(null) },
    });

    await expect
      .element(page.getByRole('radio', { name: 'Dashboard' }))
      .toBeChecked();
  });

  it('leaves the dashboard out, and shows automatic, where the server has none', async () => {
    await render(SettingsAppearanceScreen, {
      props: { home: new Preferences(null), dashboards: false },
    });

    await expect
      .element(page.getByRole('radio', { name: 'Automatic' }))
      .toBeChecked();
    await expect
      .element(page.getByRole('radio', { name: 'Dashboard' }))
      .not.toBeInTheDocument();
  });
});

describe('the language', () => {
  // A port that keeps every choice it was given.
  const choosing = (
    start: LocaleTag | undefined,
  ): LanguageSource & { picks: (LocaleTag | undefined)[] } => {
    const picks: (LocaleTag | undefined)[] = [];

    return {
      picks,
      chosen: start,
      choose: (next) => {
        picks.push(next);
      },
    };
  };
  const field = () => page.getByRole('combobox', { name: 'Language' });

  it('is offered only where the product hands in a language', async () => {
    await render(SettingsAppearanceScreen, {
      props: { home: new Preferences(null) },
    });

    await expect.element(field()).not.toBeInTheDocument();
  });

  it('shows automatic until the reader chooses, and names each language in itself', async () => {
    const language = choosing(undefined);
    await render(SettingsAppearanceScreen, {
      props: { home: new Preferences(null), language },
    });

    await expect.element(field()).toHaveTextContent('Automatic');
    await field().click();
    await page.getByRole('option', { name: 'Čeština' }).click();

    expect(language.picks).toEqual(['cs']);
  });

  it('goes back to automatic', async () => {
    const language = choosing('cs');
    await render(SettingsAppearanceScreen, {
      props: { home: new Preferences(null), language },
    });

    await expect.element(field()).toHaveTextContent('Čeština');
    await field().click();
    await page.getByRole('option', { name: 'Automatic' }).click();

    expect(language.picks).toEqual([undefined]);
  });
});
