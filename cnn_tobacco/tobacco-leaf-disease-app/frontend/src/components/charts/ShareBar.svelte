<script>
  // Satu batang bagian-terhadap-keseluruhan. Segmennya berurutan (tinggi ->
  // rendah), jadi warnanya satu hue dengan gelap-terang mengikuti urutan itu,
  // bukan merah/kuning/hijau yang tidak terbedakan pada buta warna merah-hijau.
  export let segments = [];

  let active = -1;

  $: total = segments.reduce((sum, item) => sum + item.value, 0);
  $: visible = segments.filter((item) => item.value > 0);

  function share(value) {
    if (total <= 0) return '0%';
    return `${Math.round((value / total) * 100)}%`;
  }
</script>

<div class="share-bar" role="list" aria-label="Komposisi tingkat keyakinan">
  {#each visible as item, index (item.key)}
    <div
      class="share-segment"
      class:dim={active >= 0 && active !== index}
      role="listitem"
      aria-label={`${item.label}: ${item.value} prediksi`}
      style={`flex-grow: ${item.value}; background: ${item.color};`}
      on:pointerenter={() => (active = index)}
      on:pointerleave={() => (active = -1)}
    ></div>
  {/each}
</div>

<ul class="chart-legend">
  {#each segments as item (item.key)}
    <li>
      <span class="legend-swatch" style={`background: ${item.color};`}></span>
      <span class="legend-label">{item.label}</span>
      <span class="legend-value">{item.value} · {share(item.value)}</span>
    </li>
  {/each}
</ul>
