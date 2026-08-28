<script>
  import { Check } from 'lucide-svelte';

  /**
   * Progress bertahap saat analisis berjalan.
   *
   * Daftar langkah dikirim dari halaman pemanggil supaya tidak ada langkah
   * yang ditampilkan untuk fitur yang belum aktif di backend. `activeIndex`
   * juga dikendalikan pemanggil, jadi progress mengikuti proses yang benar
   * terjadi, bukan animasi yang jalan sendiri.
   */
  export let steps = [];
  export let activeIndex = 0;

  $: safeIndex = Math.max(0, Math.min(activeIndex, steps.length - 1));
  $: percent = steps.length ? Math.round(((safeIndex + 0.5) / steps.length) * 100) : 0;
</script>

<section class="card progress-card" aria-live="polite" aria-busy="true">
  <div>
    <p class="eyebrow">Sedang diproses</p>
    <h2>{steps[safeIndex] ?? 'Memproses...'}</h2>
  </div>

  <div class="progress-track">
    <span class="progress-fill" style={`width: ${percent}%`}></span>
  </div>

  <ul class="progress-steps">
    {#each steps as step, index}
      <li class="progress-step" class:active={index === safeIndex} class:done={index < safeIndex}>
        <span class="step-mark">
          {#if index < safeIndex}<Check size={13} />{/if}
        </span>
        <span>{step}</span>
      </li>
    {/each}
  </ul>
</section>
