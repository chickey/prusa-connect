<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import CameraStage from './camera-stage.svelte';
  import { listingOf, picturesOf, PRINTER } from './cameras.fixtures';
  const camera = (() => {
    const first = listingOf()[0];
    if (first === undefined) throw new Error('Camera story fixture is missing');
    return first;
  })();
  const { Story } = defineMeta({
    title: 'Screens/Printer Detail/Camera Stage',
    component: CameraStage,
  });
</script>

<Story name="Overview" asChild>
  <div class="max-w-2xl">
    <CameraStage
      {camera}
      pictures={picturesOf(camera)}
      alt={camera.name}
      overview
      declared={undefined}
      deviceId={PRINTER}
      writable={false}
      busy={false}
      onSave={() => undefined}
      onOpenDetail={() => undefined}
    />
  </div>
</Story>

<Story name="Turned picture" asChild>
  <div class="max-w-2xl">
    <CameraStage
      camera={{ ...camera, rotation: 90 }}
      pictures={picturesOf(camera)}
      alt={camera.name}
      overview
      declared={undefined}
      deviceId={PRINTER}
      writable={false}
      busy={false}
      onSave={() => undefined}
    />
  </div>
</Story>

<Story name="Unavailable camera" asChild>
  <div class="max-w-2xl">
    <CameraStage
      camera={{ ...camera, serving: false }}
      pictures={picturesOf(camera)}
      alt={camera.name}
      overview
      declared={undefined}
      deviceId={PRINTER}
      writable={false}
      busy={false}
      onSave={() => undefined}
    />
  </div>
</Story>
