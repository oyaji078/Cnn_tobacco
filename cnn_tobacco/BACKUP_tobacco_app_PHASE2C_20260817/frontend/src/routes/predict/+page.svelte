<script>
  import { onDestroy, onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { Camera, RotateCcw, Sparkles, TriangleAlert } from 'lucide-svelte';
  import AnalysisProgress from '../../components/AnalysisProgress.svelte';
  import Alert from '../../components/Alert.svelte';
  import ImageUploader from '../../components/ImageUploader.svelte';
  import PhotoTips from '../../components/PhotoTips.svelte';
  import ResultPanel from '../../components/ResultPanel.svelte';
  import { QualityRejectedError, getDiseases, uploadPrediction } from '$lib/api';
  import {
    checkImageQuality, qualityErrorMessage, qualityValidationEnabled, validateFile
  } from '$lib/quality';
  import { takeCapturedPhoto } from '$lib/stores/capture';

  /**
   * State analisis:
   *   idle | ready | checking_quality | analyzing | success | quality_error | error
   *
   * checking_quality sudah disiapkan untuk Backend Phase 2. Selama backend
   * belum punya endpoint quality validation, state itu dilewati dan tidak ada
   * langkah "memeriksa kualitas foto" yang ditampilkan ke pengguna.
   */
  let state = 'idle';
  let file = null;
  let previewUrl = '';
  let result = null;
  let errorMessage = '';
  let qualityIssue = null;
  let diseases = [];
  let stepIndex = 0;

  // Langkah yang benar-benar terjadi saja. Langkah pemeriksaan kualitas baru
  // muncul kalau qualityValidationEnabled dinyalakan pada Phase 2.
  $: steps = qualityValidationEnabled
    ? ['Menyiapkan foto...', 'Memeriksa kualitas foto...', 'Menganalisis pola daun...', 'Menyiapkan hasil...']
    : ['Menyiapkan foto...', 'Menganalisis pola daun...', 'Menyiapkan hasil...'];

  const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

  function releasePreview() {
    if (previewUrl) URL.revokeObjectURL(previewUrl);
    previewUrl = '';
  }

  function setFile(selected) {
    const validation = validateFile(selected);
    if (!validation.ok) {
      errorMessage = validation.message;
      state = 'error';
      return;
    }

    releasePreview();
    file = selected;
    previewUrl = URL.createObjectURL(selected);
    result = null;
    errorMessage = '';
    qualityIssue = null;
    state = 'ready';
  }

  function resetAll() {
    releasePreview();
    file = null;
    result = null;
    errorMessage = '';
    qualityIssue = null;
    stepIndex = 0;
    state = 'idle';
  }

  async function analyze() {
    if (!file) return;

    errorMessage = '';
    qualityIssue = null;
    result = null;
    stepIndex = 0;
    state = 'analyzing';

    try {
      await wait(350);

      if (qualityValidationEnabled) {
        state = 'checking_quality';
        stepIndex = 1;

        const quality = await checkImageQuality(file);
        // supported=false berarti server mematikan pemeriksaan; alur lanjut
        // tanpa mengklaim foto sudah diperiksa.
        if (quality.supported && !quality.ok) {
          qualityIssue = qualityErrorMessage(quality);
          state = 'quality_error';
          return;
        }
        state = 'analyzing';
      }

      stepIndex = steps.length - 2;
      const response = await uploadPrediction(file);

      stepIndex = steps.length - 1;
      await wait(400);

      result = response;
      state = 'success';
    } catch (err) {
      // Gerbang kualitas di /api/predict adalah lapisan terakhir: kalau foto
      // ditolak di sana, tampilkan state kualitas, bukan state error server.
      if (err instanceof QualityRejectedError) {
        qualityIssue = err.message;
        state = 'quality_error';
        return;
      }
      errorMessage = err.message;
      state = 'error';
    }
  }

  onMount(async () => {
    // Foto dari layar kamera (/scan) diteruskan lewat store sementara.
    const captured = takeCapturedPhoto();
    if (captured) setFile(captured);

    try {
      diseases = (await getDiseases()) ?? [];
    } catch {
      // Nama tampilan Top-3 punya cadangan dari mapping kelas, jadi kegagalan
      // di sini tidak perlu menghentikan alur identifikasi.
      diseases = [];
    }
  });

  onDestroy(releasePreview);
</script>

<svelte:head>
  <title>Identifikasi Daun Tembakau — TobacClassify</title>
</svelte:head>

<div class="container medium page stack lg">
  <header class="page-header">
    <h1>Identifikasi Daun Tembakau</h1>
    <p class="page-subtitle">Ambil atau unggah satu foto daun yang akan dianalisis.</p>
  </header>

  {#if state === 'idle'}
    <!-- Dua aksi utama diletakkan lebih dulu supaya langkah berikutnya jelas,
         panduan foto menyusul sebagai pendukung. -->
    <div class="picker-actions">
      <button class="button" type="button" on:click={() => goto('/scan')}>
        <Camera size={20} /> Ambil Foto
      </button>
      <ImageUploader
        label="Pilih dari Galeri"
        variant="secondary"
        on:selected={(event) => setFile(event.detail.file)}
      />
    </div>

    <section>
      <h2 class="section-title">Panduan foto singkat</h2>
      <PhotoTips />
    </section>
  {:else if state === 'ready'}
    <!-- Setelah foto dipilih, pratinjau menjadi elemen utama halaman. -->
    <section class="card">
      <div class="card-head">
        <div>
          <p class="eyebrow">Langkah 2 dari 2</p>
          <h2>Pratinjau foto</h2>
        </div>
      </div>
      <div class="preview-stage">
        <img src={previewUrl} alt="Pratinjau foto daun yang akan dianalisis" />
      </div>
      <p class="preview-caption">Pastikan daun dan gejalanya terlihat jelas sebelum dianalisis.</p>

      <div class="picker-actions" style="margin-top: 16px">
        <button class="button secondary" type="button" on:click={resetAll}>
          <RotateCcw size={19} /> Ganti Foto
        </button>
        <button class="button" type="button" on:click={analyze}>
          <Sparkles size={20} /> Analisis Gambar
        </button>
      </div>
    </section>
  {:else if state === 'analyzing' || state === 'checking_quality'}
    <AnalysisProgress {steps} activeIndex={stepIndex} />

    {#if previewUrl}
      <div class="preview-stage">
        <img src={previewUrl} alt="Foto daun yang sedang dianalisis" />
      </div>
    {/if}
  {:else if state === 'quality_error'}
    <section class="card">
      <div class="card-head">
        <div>
          <p class="eyebrow">Pemeriksaan foto</p>
          <h2>Foto belum dapat dianalisis</h2>
        </div>
      </div>
      <Alert tone="warn">{qualityIssue}</Alert>
      <div class="button-row two" style="margin-top: 16px">
        <button class="button" type="button" on:click={resetAll}>
          <Camera size={18} /> Ambil Foto Ulang
        </button>
        <a class="button secondary" href="/guide">Lihat Panduan Foto</a>
      </div>
    </section>
  {:else if state === 'error'}
    <section class="card">
      <div class="card-head">
        <div>
          <p class="eyebrow">Analisis gagal</p>
          <h2>Foto belum dapat dianalisis</h2>
        </div>
        <TriangleAlert size={22} />
      </div>
      <Alert tone="error">{errorMessage}</Alert>
      <div class="button-row two" style="margin-top: 16px">
        {#if file}
          <button class="button" type="button" on:click={analyze}>Coba Lagi</button>
          <button class="button secondary" type="button" on:click={resetAll}>
            <Camera size={18} /> Ambil Foto Ulang
          </button>
        {:else}
          <button class="button" type="button" on:click={resetAll}>Kembali</button>
        {/if}
      </div>
    </section>
  {:else if state === 'success'}
    <ResultPanel {result} {previewUrl} {diseases} on:retake={resetAll} />
  {/if}
</div>
