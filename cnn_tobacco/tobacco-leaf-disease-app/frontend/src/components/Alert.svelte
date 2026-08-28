<script>
  import { CircleAlert, CircleCheck, Info, TriangleAlert } from 'lucide-svelte';

  /** tone: info | warn | error | success | note */
  export let tone = 'info';
  export let title = '';

  const ICONS = {
    info: Info,
    note: Info,
    warn: TriangleAlert,
    error: CircleAlert,
    success: CircleCheck
  };

  $: icon = ICONS[tone] ?? Info;
</script>

<div class={`alert ${tone}`} role={tone === 'error' ? 'alert' : undefined}>
  <svelte:component this={icon} size={18} />
  <div class="alert-body">
    {#if title}<p class="alert-title">{title}</p>{/if}
    <slot />
  </div>
</div>
