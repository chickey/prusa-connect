<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import SettingsUpdatesScreen from './settings-updates-screen.svelte';
  import { phaseSource } from '../portal-pairing/story-source';
  import {
    maintenanceSource,
    preparedUpgrade,
    reviewsNeedingApproval,
    storyVersion,
  } from './story-source';

  const asset = (name: string, size: number) => ({
    name,
    url: `https://example.com/${name}`,
    size,
  });
  const releaseOf = (version: string) => ({
    version,
    name: `Release ${version}`,
    notes:
      'Faster uploads to the printers.\nA camera that stops answering is shown as offline.',
    published_at: '2026-11-24T18:01:38Z',
    prerelease: false,
    binary: asset('prusa_connect_aarch64', 61_055_464),
    sums: asset('SHA256SUMS', 86),
    signature: asset('SHA256SUMS.sig', 171),
  });
  const githubRelease = releaseOf('1.3.0');

  const { Story } = defineMeta({
    title: 'Parts/Screen components/Settings Updates',
    component: SettingsUpdatesScreen,
  });
</script>

<Story name="Disconnected" asChild>
  <SettingsUpdatesScreen source={maintenanceSource()} />
</Story>

<Story name="Pairing" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({ portal: phaseSource('code') })}
  />
</Story>

<Story name="Paired" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({ portal: phaseSource('paired') })}
  />
</Story>

<Story name="Releases From GitHub" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({ releases: [githubRelease] })}
  />
</Story>

<Story name="Repository From Configuration" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({
      portal: phaseSource('paired'),
      version: {
        ...storyVersion,
        update_portal: false,
        update_repository: 'acme/connect',
      },
      releases: [githubRelease],
    })}
  />
</Story>

<Story name="Older Releases Folded" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({
      releases: [releaseOf('1.4.0'), releaseOf('1.3.0'), releaseOf('1.2.5')],
    })}
  />
</Story>

<Story name="Release Staged" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({
      releases: [releaseOf('1.4.0'), releaseOf('1.3.0')],
      upgrade: preparedUpgrade(),
    })}
  />
</Story>

<Story name="Offline" asChild>
  <SettingsUpdatesScreen source={maintenanceSource()} method="offline" />
</Story>

<Story name="Extensions Need Approval" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({
      upgrade: preparedUpgrade({
        extension_reviews: reviewsNeedingApproval,
      }),
    })}
    method="offline"
  />
</Story>

<Story name="Extensions Reviewed" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({
      upgrade: preparedUpgrade({
        extension_reviews: [
          {
            module: 'github.com/example/fleet-tools',
            version: '2.1.0',
            installed_version: '2.0.0',
            asks: ['read printers'],
          },
          {
            module: 'github.com/example/label-printer',
            version: '0.3.0',
          },
        ],
      }),
    })}
    method="offline"
  />
</Story>

<Story name="Rolled Back With Databases To Restore" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({
      upgrade: preparedUpgrade({
        state: 'rolled-back',
        failure: 'the candidate did not start within 90 seconds',
        external_restore: ['prusa_connect', 'farm_module'],
      }),
      history: [
        preparedUpgrade({
          id: 'online-0',
          from_version: '1.1.0',
          to_version: '1.2.0',
          state: 'rolled-back',
          updated_at: '2026-10-20T08:30:00Z',
          external_restore: ['prusa_connect'],
        }),
      ],
    })}
  />
</Story>

<Story name="Update Server Limited" asChild>
  <SettingsUpdatesScreen
    source={maintenanceSource({
      portal: phaseSource('paired'),
      releaseError: {
        code: 'core.resource/UPGRADE_SERVER_LIMITED',
        message: 'the update server asks to wait 300 seconds',
        params: { retry_after_seconds: 300 },
        status: 429,
        traceId: 'limited-trace',
      },
      releaseRetryAt: Date.now() + 300_000,
    })}
  />
</Story>
