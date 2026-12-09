<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import ReleaseNotes from './release-notes.svelte';

  const { Story } = defineMeta({
    title: 'Parts/Screen components/Release Notes',
    component: ReleaseNotes,
  });

  const mixed = [
    '## Added',
    '',
    '- One item that',
    '  wraps over two lines.',
    '- A `code` word, a **bold** word and a [link](https://example.com/notes).',
    '',
    '### Steps',
    '',
    '1. Stop the printer.',
    '2. Install the update.',
    '',
    '```bash',
    'prusa-connect --version',
    '```',
    '',
    '| Printer | Status |',
    '| ------- | ------ |',
    '| MK4S    | Ready  |',
  ].join('\n');

  const resumed = '1. First.\n\n2. Second.\n3. Third.';
  const nested = '1. a\n   - b\n2. c';
  const wrapped =
    '- A caller that closes the request is counted as\n  499. It was logged as an error.';
</script>

<Story name="Mixed" asChild>
  <ReleaseNotes text={mixed} />
</Story>

<Story name="Numbered List Resumes" asChild>
  <ReleaseNotes text={resumed} />
</Story>

<Story name="Numbered List After A Bullet" asChild>
  <ReleaseNotes text={nested} />
</Story>

<Story name="Wrapped Bullet With A Number" asChild>
  <ReleaseNotes text={wrapped} />
</Story>
