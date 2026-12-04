// Which language this application starts in, and its own catalogue.
//
// The order is the one `.agents/rules/frontend-i18n.md` rule 8 sets: the
// setting the person chose, then what the browser asks for, then the language
// this deployment configured, then English. The setting is kept in this
// browser's local storage, as the theme and the home page are, and nowhere
// else. It is a preference and not a fact about the account, so it does not
// belong in a request. Automatic, under Settings, Appearance, forgets it.
//
// `core.frontend.default_language` sits below the browser on purpose: a
// person whose browser asks for a language this app ships reads it in that
// language wherever the server stands.
//
// The application's own texts live under the `app` namespace, registered the
// same way a module's are (ADR-20260911-4p6 rule 18). The shell has few of them: the
// screens are the component library's and their texts come with them.
import {
  locale,
  type LocaleTag,
  localeOf,
  type Messages,
  registerCatalogue,
  SOURCE_LOCALE,
} from '@prusa/connect-ui/i18n';

// Every `<lang>.json` in `../locales`, so a translator adds a language of the
// shell's own texts with one file and no code. A key a file leaves out falls
// back to English (frontend-i18n.md rule 6).
const files = import.meta.glob<Messages>('../locales/*.json', {
  eager: true,
  import: 'default',
});

/** The shell's catalogues by language tag, English among them. */
export const APP_CATALOGUES: ReadonlyMap<string, Messages> = new Map(
  Object.entries(files).map(([path, messages]) => [
    path.slice(path.lastIndexOf('/') + 1, -'.json'.length),
    messages,
  ]),
);

/** The namespace this application's own texts are merged under. */
export const APP_NAMESPACE = 'app';

/** The `localStorage` key the chosen language is kept under. */
export const LOCALE_STORAGE_KEY = 'prusa-connect.locale';

/** What the person chose, when this browser remembers a choice. */
const stored = (): string | undefined => {
  try {
    return globalThis.localStorage.getItem(LOCALE_STORAGE_KEY) ?? undefined;
  } catch {
    // A browser with storage switched off is a browser with no setting.
    return undefined;
  }
};

/** Keeps the choice for the next page. */
const remember = (tag: LocaleTag): void => {
  try {
    globalThis.localStorage.setItem(LOCALE_STORAGE_KEY, tag);
  } catch {
    // Nothing to do: the language is still set for this page.
  }
};

const forget = (): void => {
  try {
    globalThis.localStorage.removeItem(LOCALE_STORAGE_KEY);
  } catch {
    // Nothing to do: a setting nothing could write is not there to forget.
  }
};

/**
 * The first language this browser asks for that the app has a catalogue for,
 * the stored setting first. `undefined` means this browser has said nothing
 * the app can act on, which is where the deployment's own default belongs.
 */
const asked = (preferred: readonly string[]): LocaleTag | undefined => {
  for (const tag of [stored() ?? '', ...preferred]) {
    const found = localeOf(tag);
    if (found) return found;
  }

  return undefined;
};

// True once the language came from this browser. The server's own default is
// then not applied over it.
let decided = false;

// What the browser asked for, and the server's default as last read, for a
// person who goes back to automatic.
let browserAsks: readonly string[] = [];
let serverDefault: string = SOURCE_LOCALE;

/**
 * Reads the catalogue in, chooses the language, and answers the tag it chose.
 * `main.ts` calls it once before the application mounts.
 */
export const startLocale = (
  preferred: readonly string[] = globalThis.navigator.languages,
): LocaleTag => {
  for (const [language, messages] of APP_CATALOGUES) {
    registerCatalogue(APP_NAMESPACE, language, messages);
  }

  browserAsks = preferred;
  const found = asked(preferred);
  decided = found !== undefined;

  return locale.set(found ?? SOURCE_LOCALE);
};

/**
 * Takes `core.frontend.default_language`. It is the opening language and not
 * a choice, so it is not kept for the next page and it gives way to a browser
 * that already asked for one.
 */
export const applyDefaultLocale = (tag: string): LocaleTag => {
  serverDefault = tag;
  if (decided) return locale.current;

  return locale.set(tag);
};

/**
 * What PrusaSlicer, or another app that shows the page, asks for. It wins on
 * this page and is not kept, because the app names it again each time it
 * opens the page. A slicer switched to another language is then followed.
 */
export const pageLocale = (tag: string): LocaleTag => {
  decided = true;

  return locale.set(tag);
};

/** What the language control does: set it, and keep it for the next page. */
export const chooseLocale = (tag: string): LocaleTag => {
  const chosen = pageLocale(tag);
  remember(chosen);

  return chosen;
};

/** The language the person chose, or `undefined` where they chose none. */
export const chosenLocale = (): LocaleTag | undefined =>
  localeOf(stored() ?? '');

/**
 * What Automatic does: forget the choice, and take the browser's language,
 * else the server's default.
 */
export const followLocale = (): LocaleTag => {
  forget();
  const found = asked(browserAsks);
  decided = found !== undefined;

  return locale.set(found ?? serverDefault);
};
