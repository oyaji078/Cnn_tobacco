<script>
  export let result;

  $: confidenceValue = result?.confidence ? Math.round(result.confidence * 10000) / 100 : 0;
  $: fillWidth = Math.max(0, Math.min(100, confidenceValue));
</script>

{#if result}
  <section class="panel" aria-live="polite">
    {#if result.status === 'low_confidence'}
      <p class="pill warn">Kepercayaan rendah</p>
      <h2 class="result-title">Hasil belum pasti</h2>
      <p>{result.message}</p>
    {:else}
      <p class="pill ok">{result.confidence_level}</p>
      <h2 class="result-title">{result.display_name}</h2>
      <p class="muted">{result.prediction}</p>
      <div class="confidence-track" aria-label="Confidence score">
        <div class="confidence-fill" style={`width: ${fillWidth}%`}></div>
      </div>
      <p><strong>{result.confidence_percent}</strong> confidence</p>
      <p>{result.recommendation}</p>
      <p class="muted">Model: {result.model_version}</p>
    {/if}
  </section>
{/if}
