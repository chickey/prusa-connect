<!-- A first run that finishes as soon as it is drawn, as the wizard does
     after the server restarted with the settings a person chose. -->
<script lang="ts">
  import { onMount } from 'svelte';

  let {
    onfinish,
  }: {
    onfinish: (
      credentials: { username: string; password: string } | undefined,
    ) => Promise<void>;
  } = $props();

  onMount(() => {
    void onfinish(undefined);
  });
</script>
