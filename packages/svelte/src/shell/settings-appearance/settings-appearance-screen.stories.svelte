<script module lang="ts">
  import { SvelteMap } from 'svelte/reactivity';
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import type { HomePreference } from '../../domain';
  import type { LocaleTag } from '../../i18n';
  import { HOME_STORAGE_KEY, Preferences } from '../../data/preferences.svelte';
  import SettingsAppearanceScreen from './settings-appearance-screen.svelte';
  import type { LanguageSource } from './types';

  const { Story } = defineMeta({
    title: 'Parts/Screen components/Settings Appearance',
    component: SettingsAppearanceScreen,
  });

  /** The real store over a map instead of `localStorage`. */
  const holding = (start: HomePreference): Preferences => {
    const map = new SvelteMap<string, string>([[HOME_STORAGE_KEY, start]]);

    return new Preferences({
      getItem: (key) => map.get(key) ?? null,
      setItem: (key, value) => {
        map.set(key, value);
      },
    });
  };

  /** A language port over a map, so the story redraws on a pick. */
  const speaking = (start: LocaleTag): LanguageSource => {
    const map = new SvelteMap<string, LocaleTag>([['chosen', start]]);

    return {
      get chosen() {
        return map.get('chosen');
      },
      choose: (next) => {
        if (next === undefined) map.delete('chosen');
        else map.set('chosen', next);
      },
    };
  };
</script>

<!-- Every control but the home page is the library's own singleton. -->
<Story name="Default" args={{ home: holding('all-printers') }} />

<Story name="Opens On The Printer" args={{ home: holding('my-printer') }} />

<Story name="Opens By The Count" args={{ home: holding('auto') }} />

<!-- The language control shows only where the product hands in a port. -->
<Story
  name="With A Chosen Language"
  args={{
    home: holding('all-printers'),
    language: speaking('cs'),
  }}
/>
