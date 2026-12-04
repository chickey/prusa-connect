import {
  CHART_METRICS_STORAGE_KEY,
  HOME_STORAGE_KEY,
  PRINTER_STORAGE_KEY,
} from './data/preferences.svelte';
import {
  CLOCK_STORAGE_KEY,
  TEMPERATURE_STORAGE_KEY,
} from './i18n/formatting.svelte';
import {
  DEFAULT_VIEWS_STORAGE_KEY,
  ROWS_STORAGE_KEY,
} from './primitives/view-preferences/view-preferences.svelte';
import {
  REFERENCE_COLOR_MODE_KEY,
  THEME_STORAGE_KEY,
} from './styles/theme.svelte';
import { LISTING_KEY_PREFIX } from './primitives/listing-state/listing-state.svelte';
import { FILAMENT_KEY_PREFIX } from './shell/printers/filament-colors';
import { TEXT_SIZE_STORAGE_KEY } from './styles/text-size.svelte';

/**
 * The `localStorage` keys the core writes for its own preferences: how this
 * browser draws and writes things, the start page, the printer `my-printer`
 * means, the rows per page and the default views.
 */
export const CORE_STORAGE_KEYS: ReadonlySet<string> = new Set([
  THEME_STORAGE_KEY,
  REFERENCE_COLOR_MODE_KEY,
  TEXT_SIZE_STORAGE_KEY,
  CLOCK_STORAGE_KEY,
  TEMPERATURE_STORAGE_KEY,
  HOME_STORAGE_KEY,
  PRINTER_STORAGE_KEY,
  CHART_METRICS_STORAGE_KEY,
  ROWS_STORAGE_KEY,
  DEFAULT_VIEWS_STORAGE_KEY,
]);

/** The prefixes of the core's own `localStorage` families: saved listing views and filament choices. */
export const CORE_STORAGE_PREFIXES: readonly string[] = [
  LISTING_KEY_PREFIX,
  FILAMENT_KEY_PREFIX,
];
