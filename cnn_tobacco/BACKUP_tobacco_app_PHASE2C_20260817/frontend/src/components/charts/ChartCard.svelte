<script>
  import { BarChart3, Table2 } from 'lucide-svelte';

  export let title = '';
  export let subtitle = '';
  // Grafik selalu punya kembaran tabel supaya nilainya tetap terbaca tanpa
  // bergantung pada warna atau hover.
  export let empty = false;
  export let emptyText = 'Belum ada data pada rentang ini.';

  let showTable = false;
</script>

<section class="panel chart-card">
  <div class="chart-card-head">
    <div>
      <h2>{title}</h2>
      {#if subtitle}<p class="muted chart-subtitle">{subtitle}</p>{/if}
    </div>
    {#if !empty}
      <button class="chart-toggle" aria-pressed={showTable} on:click={() => (showTable = !showTable)}>
        {#if showTable}<BarChart3 size={15} /> Grafik{:else}<Table2 size={15} /> Tabel{/if}
      </button>
    {/if}
  </div>

  {#if empty}
    <p class="muted chart-empty">{emptyText}</p>
  {:else if showTable}
    <div class="table-wrap"><slot name="table" /></div>
  {:else}
    <slot />
  {/if}
</section>
