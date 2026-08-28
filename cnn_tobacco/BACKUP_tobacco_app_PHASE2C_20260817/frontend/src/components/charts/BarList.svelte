<script>
  // Batang horizontal satu warna. Kategori di sini nominal, jadi panjang
  // batang yang membawa besaran, bukan gradasi warna.
  export let items = [];
  export let color = '#1f6b42';
  export let scaleMax = 0;
  export let format = (value) => new Intl.NumberFormat('id-ID').format(value);
  export let noteOf = null;

  let active = -1;

  $: max = scaleMax > 0 ? scaleMax : items.reduce((acc, item) => Math.max(acc, item.value), 0) || 1;
</script>

<div class="bar-list" role="list">
  {#each items as item, index (item.key)}
    <div
      class="bar-row"
      class:active={active === index}
      role="listitem"
      on:pointerenter={() => (active = index)}
      on:pointerleave={() => (active = -1)}
    >
      <p class="bar-label" title={item.label}>{item.label}</p>
      <div class="bar-track">
        <span
          class="bar-fill"
          style={`width: ${Math.min(100, (item.value / max) * 100)}%; background: ${color};`}
          class:empty={item.value <= 0}></span>
      </div>
      <p class="bar-value">{format(item.value)}</p>
      {#if noteOf}
        <p class="bar-note">{noteOf(item)}</p>
      {/if}
    </div>
  {/each}
</div>
