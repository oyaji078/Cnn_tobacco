<script>
  import { onMount } from 'svelte';
  import { BookOpen, CircleCheck, Layers, ScanLine, Sparkles, Stethoscope, TriangleAlert } from 'lucide-svelte';
  import { getHealth } from '$lib/api';
  import { CLASS_COUNT } from '$lib/classes';

  // Halaman pengguna hanya perlu tahu sistem siap atau tidak. Detail teknis
  // seperti versi model dan nama berkas hanya ditampilkan di panel admin.
  let health = null;
  let statusError = '';

  onMount(async () => {
    try {
      health = await getHealth();
    } catch (err) {
      statusError = err.message;
    }
  });

  $: systemReady = health?.status === 'ok' && health?.model_ready === true;
</script>

<svelte:head>
  <title>TobacClassify — Identifikasi Kondisi Daun Tembakau</title>
</svelte:head>

<div class="container wide page stack lg">
  <section class="hero">
    <div class="hero-inner">
      <p class="eyebrow">TobacClassify</p>
      <h1>Identifikasi Kondisi Daun Tembakau</h1>
      <p class="hero-subtitle">
        Gunakan foto daun untuk mendapatkan hasil identifikasi awal berbasis Artificial Intelligence.
      </p>

      <div class="hero-actions">
        <a class="button" href="/predict">
          <ScanLine size={19} />
          Mulai Identifikasi
        </a>
        <a class="button secondary" href="/guide">
          <BookOpen size={19} />
          Lihat Panduan Foto
        </a>
      </div>

      <p class="disclaimer">
        Sistem merupakan alat bantu identifikasi awal dan tidak menggantikan pemeriksaan penyuluh
        pertanian atau tenaga ahli.
      </p>
    </div>

    <div class="hero-photo">
      <img src="/hero-daun-tembakau.jpg" alt="Daun tembakau di lahan" />
    </div>
  </section>

  <section class="grid three">
    <article class="feature-card">
      <span class="feature-icon"><Layers size={20} /></span>
      <h3>{CLASS_COUNT} Kelas Kondisi Daun</h3>
      <p>
        Sistem mengenali enam kondisi daun tembakau: Brown Spot, CMV, Frog Eye, Healthy, TMV, dan
        Wildfire.
      </p>
    </article>

    <article class="feature-card">
      <span class="feature-icon"><Sparkles size={20} /></span>
      <h3>Analisis Berbasis AI</h3>
      <p>
        Foto daun diproses menggunakan model Convolutional Neural Network EfficientNetV2-B0 yang
        berjalan di server aplikasi.
      </p>
    </article>

    <article class="feature-card">
      <span class="feature-icon"><Stethoscope size={20} /></span>
      <h3>Hasil Identifikasi dan Informasi Penanganan Awal</h3>
      <p>
        Setiap hasil dilengkapi deskripsi kondisi, gejala umum, pencegahan, dan penanganan awal
        sebagai bahan pertimbangan.
      </p>
    </article>
  </section>

  {#if health || statusError}
    <div class="status-strip">
      {#if systemReady}
        <span class="pill ok"><CircleCheck size={15} /> Sistem siap digunakan</span>
      {:else}
        <span class="pill warn">
          <TriangleAlert size={15} /> Sistem belum siap digunakan
        </span>
        <span class="muted small">
          Fitur identifikasi belum dapat dipakai untuk sementara. Silakan coba beberapa saat lagi.
        </span>
      {/if}
    </div>
  {/if}
</div>
