import { type LocaleTag, localeOf } from '@prusa/connect-ui/i18n';

/**
 * The language of this page for the language PrusaSlicer names, such as
 * `cs_CZ`. Catalan is read as Spanish. A language this app ships no catalogue
 * for is undefined, so the page keeps the language it chose without the
 * slicer: the person's own choice, the browser's, or the server's default.
 */
export const slicerLanguage = (named: string): LocaleTag | undefined => {
  if (named === 'ca_ES') return 'es';

  return localeOf(named.replace('_', '-'));
};
