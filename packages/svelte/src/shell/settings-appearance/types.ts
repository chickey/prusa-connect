import type { HomePreference } from '../../domain';
import type { LocaleTag } from '../../i18n';

/** Which page this browser opens on. */
export interface HomeSource {
  /** Where this browser lands, `auto` being "read the printer count". */
  readonly home: HomePreference;
  setHome(next: HomePreference): void;
}

/** The language this browser's reader chose, or none to go automatic. */
export interface LanguageSource {
  /** `undefined` is automatic: the browser's language, then the server's. */
  readonly chosen: LocaleTag | undefined;
  choose(next: LocaleTag | undefined): void;
}

export interface SettingsAppearanceScreenProps {
  home: HomeSource;
  /** The language control. Left out, the page offers none. */
  language?: LanguageSource;
  /** False on a server that leaves dashboards out, which hides that choice. */
  dashboards?: boolean;
}
