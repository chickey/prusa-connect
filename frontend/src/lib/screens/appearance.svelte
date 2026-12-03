<script lang="ts">
  import { t } from '@prusa/connect-ui/i18n';
  import {
    SettingsAppearanceScreen,
    SettingsScreen,
  } from '@prusa/connect-ui/shell';

  import { LanguageChoice } from '../language-choice.svelte';
  import type { AppContext } from '../screens';

  let { ctx }: { ctx: AppContext } = $props();

  // Read from storage each time the page opens, so a language the slicer
  // sent since is the one shown.
  const language = new LanguageChoice();
</script>

<SettingsScreen title={t('settingsAppearance.title')}>
  <SettingsAppearanceScreen
    home={ctx.preferences}
    {language}
    dashboards={ctx.settings.dashboards}
  />
</SettingsScreen>
