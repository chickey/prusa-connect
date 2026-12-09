<script lang="ts">
  import { parseReleaseNotes, type Inline } from './release-notes';

  let { text }: { text: string } = $props();

  const blocks = $derived(parseReleaseNotes(text));
</script>

{#snippet inline(parts: Inline[])}
  {#each parts as part, i (i)}
    {#if part.kind === 'code'}
      <code class="font-mono text-sm">{part.text}</code>
    {:else if part.kind === 'bold'}
      <strong>{part.text}</strong>
    {:else if part.kind === 'link'}
      <a
        class="underline"
        href={part.href}
        target="_blank"
        rel="noopener noreferrer">{part.text}</a
      >
    {:else}
      {part.text}
    {/if}
  {/each}
{/snippet}

<div
  class="text-body flex flex-col gap-3 wrap-anywhere"
  data-part="release-notes"
>
  {#each blocks as block, i (i)}
    {#if block.kind === 'heading'}
      {#if block.level === 3}
        <h3 class="font-semibold">{@render inline(block.inlines)}</h3>
      {:else}
        <h4 class="font-semibold">{@render inline(block.inlines)}</h4>
      {/if}
    {:else if block.kind === 'list'}
      {#if block.ordered}
        <ol class="flex list-decimal flex-col gap-1 ps-9" start={block.start}>
          {#each block.items as item, j (j)}
            <li>{@render inline(item)}</li>
          {/each}
        </ol>
      {:else}
        <ul class="flex list-disc flex-col gap-1 ps-7">
          {#each block.items as item, j (j)}
            <li>{@render inline(item)}</li>
          {/each}
        </ul>
      {/if}
    {:else if block.kind === 'code'}
      <pre class="overflow-x-auto font-mono text-sm"><code>{block.text}</code
        ></pre>
    {:else}
      <p class="whitespace-pre-line">{@render inline(block.inlines)}</p>
    {/if}
  {/each}
</div>
