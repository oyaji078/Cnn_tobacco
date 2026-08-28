<script>
  import { formatPercent } from '$lib/format';

  /**
   * Daftar kemungkinan teratas.
   *
   * `items` HARUS berasal dari field `probabilities` response backend. Kalau
   * backend tidak mengirimnya, pemanggil mengirim array kosong dan komponen
   * ini menampilkan keterangan apa adanya - tidak pernah mengarang nilai.
   */
  export let items = [];
  export let title = 'Kemungkinan lain';
</script>

<section class="card">
  <div class="card-head">
    <h2>{title}</h2>
  </div>

  {#if items.length === 0}
    <p class="muted small">
      Rincian probabilitas per kelas belum dikirim oleh server untuk hasil ini.
    </p>
  {:else}
    <ol class="top-list">
      {#each items as item, index (item.className)}
        <li class="top-row" class:lead={index === 0}>
          <span class="top-rank">{index + 1}</span>
          <span class="top-name">{item.label}</span>
          <span class="top-value">{formatPercent(item.value, 2)}</span>
          <span class="top-track">
            <span style={`width: ${Math.max(0, Math.min(100, item.value * 100))}%`}></span>
          </span>
        </li>
      {/each}
    </ol>
  {/if}
</section>
