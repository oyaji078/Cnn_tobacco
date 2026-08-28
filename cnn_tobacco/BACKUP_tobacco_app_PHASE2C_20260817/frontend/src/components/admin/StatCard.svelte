<script>
  import { NOT_AVAILABLE } from '$lib/format';

  export let icon = null;
  export let label = '';
  /** Nilai apa adanya dari backend. null/undefined ditampilkan "Belum tersedia". */
  export let value = null;
  export let note = '';
  /** true untuk nilai teks panjang (mis. versi model), bukan angka besar. */
  export let text = false;

  $: available = value !== null && value !== undefined && String(value).trim() !== '';
</script>

<article class="stat-card">
  <p class="stat-head">
    {#if icon}<svelte:component this={icon} size={16} />{/if}
    {label}
  </p>

  {#if available}
    <p class="stat-value" class:text>{value}</p>
  {:else}
    <p class="stat-value unavailable">{NOT_AVAILABLE}</p>
  {/if}

  {#if note}<p class="stat-note">{note}</p>{/if}
  <slot />
</article>
