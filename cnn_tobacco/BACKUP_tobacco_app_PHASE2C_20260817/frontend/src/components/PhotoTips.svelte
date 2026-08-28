<script>
  import { Check, X } from 'lucide-svelte';

  /** Panduan foto singkat. Dipakai di halaman identifikasi dan halaman panduan. */
  export let compact = false;

  const good = [
    'Satu daun menjadi objek utama',
    'Daun terlihat jelas',
    'Gejala pada daun terlihat',
    'Cahaya cukup',
    'Gambar tidak blur'
  ];

  const bad = [
    'Daun terlalu jauh',
    'Banyak daun bertumpuk',
    'Foto terlalu gelap',
    'Gambar blur'
  ];
</script>

<div class="tips-grid">
  <section class="tips-card good">
    <h3><Check size={17} /> Foto yang disarankan</h3>
    <ul class="tips-list">
      {#each good as item}
        <li><Check size={15} /> <span>{item}</span></li>
      {/each}
    </ul>
  </section>

  <section class="tips-card bad">
    <h3><X size={17} /> Hindari</h3>
    <ul class="tips-list">
      {#each bad as item}
        <li><X size={15} /> <span>{item}</span></li>
      {/each}
    </ul>
  </section>
</div>

{#if !compact}
  <p class="muted small" style="margin-top: 10px">
    Kualitas foto sangat memengaruhi hasil identifikasi. Foto yang jelas membuat pola daun lebih mudah dikenali sistem.
  </p>
{/if}
