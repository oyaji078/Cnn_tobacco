<script>
  import { API_BASE_URL } from '$lib/api';

  export let imageUrl = '';
  export let heatmapUrl = '';
  export let showHeatmap = true;
  export let alt = 'Gambar daun tembakau';
  export let fullscreen = false;

  $: resolvedHeatmapUrl = heatmapUrl?.startsWith('/storage') ? `${API_BASE_URL}${heatmapUrl}` : heatmapUrl;
</script>

<div class="heatmap-stage" class:fullscreen-heatmap={fullscreen}>
  {#if imageUrl}
    <img class="heatmap-base" src={imageUrl} {alt} />
  {:else}
    <div class="heatmap-empty">Belum ada gambar</div>
  {/if}

  {#if imageUrl && resolvedHeatmapUrl && showHeatmap}
    <img class="heatmap-layer" src={resolvedHeatmapUrl} alt="Indikasi area penyakit" />
    <span class="heatmap-label">Indikasi area</span>
  {/if}
</div>
