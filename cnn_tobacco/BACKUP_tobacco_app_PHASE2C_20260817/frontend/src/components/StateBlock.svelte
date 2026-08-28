<script>
  import { Inbox } from 'lucide-svelte';

  /** Empty state / error state seragam untuk semua halaman. */
  export let icon = Inbox;
  export let title = '';
  export let text = '';
  export let tone = 'empty';
</script>

<div class="state-block" class:error={tone === 'error'}>
  <span class="state-icon"><svelte:component this={icon} size={24} /></span>
  {#if title}<p class="state-title">{title}</p>{/if}
  {#if text}<p class="state-text">{text}</p>{/if}
  <slot />
</div>
