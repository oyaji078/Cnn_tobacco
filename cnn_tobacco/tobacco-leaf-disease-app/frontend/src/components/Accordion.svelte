<script>
  import { ChevronDown } from 'lucide-svelte';

  export let title = '';
  export let icon = null;
  export let open = false;
</script>

<section class="accordion" class:open>
  <button
    class="accordion-trigger"
    type="button"
    aria-expanded={open}
    on:click={() => (open = !open)}
  >
    {#if icon}
      <span class="accordion-icon"><svelte:component this={icon} size={16} /></span>
    {/if}
    <span>{title}</span>
    <ChevronDown class="chev" size={18} />
  </button>

  {#if open}
    <div class="accordion-panel">
      <slot />
    </div>
  {/if}
</section>
