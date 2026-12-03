// The language control of Settings, Appearance: the language the person
// chose, or automatic.
import type { LocaleTag } from '@prusa/connect-ui/i18n';

import { chooseLocale, chosenLocale, followLocale } from './i18n';

/** Shared with the screen, so a class (svelte-5.md). */
export class LanguageChoice {
  #chosen = $state<LocaleTag | undefined>(chosenLocale());

  get chosen(): LocaleTag | undefined {
    return this.#chosen;
  }

  choose(next: LocaleTag | undefined): void {
    if (next === undefined) followLocale();
    else chooseLocale(next);
    this.#chosen = next;
  }
}
