// The bundle's entry. The app imports this file and calls what it default
// exports, handing it the one object a module receives.
import { defineModule } from '@prusa/connect-ui/slots';

import CameraOverlay from './camera-overlay.svelte';
import CameraView from './camera-view.svelte';
import { held, hold } from './held';
import HowTo from './how-to.svelte';
import SettingsPage from './settings-page.svelte';
import './styles.css';

export default defineModule((host) => {
  hold(host);

  // The four the manifest declares under contributes.
  host.register.settings('how-to', HowTo);
  host.register.settings('cameras', SettingsPage);
  host.register.cameraOverlay('buddy3d', CameraOverlay);
  host.register.cameraView('buddy3d', CameraView);

  // The core's Settings tab shows plain titles and the address in use.
  const { store, t } = held();
  host.describeSetting?.('address', {
    title: t('settings.address'),
    placeholder: () => store.address(),
  });
  host.describeSetting?.('snapshot_interval', {
    title: t('settings.snapshotInterval'),
  });
});
