<script lang="ts">
  import type { Camera } from '../data';
  import CameraPicture from '../shell/printer-cameras/camera-picture.svelte';
  import { provideCameraTools } from '../shell/printer-cameras/camera-tools.svelte';
  import type { CameraPictures } from '../shell/printer-cameras/types';

  let {
    camera,
    pictures,
    playing = $bindable(false),
  }: { camera: Camera; pictures: CameraPictures; playing?: boolean } = $props();
  const tools = provideCameraTools();
</script>

<CameraPicture {camera} {pictures} bind:playing alt="probe" />
<p data-testid="state">{tools.pictureFailed ? 'failed' : 'fine'}</p>
