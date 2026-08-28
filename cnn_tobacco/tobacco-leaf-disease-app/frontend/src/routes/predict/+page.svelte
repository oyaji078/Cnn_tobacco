<script>
  import { onDestroy, onMount } from 'svelte';
  import { browser } from '$app/environment';
  import { ArrowLeft, Camera, RotateCcw, Sparkles, TriangleAlert } from 'lucide-svelte';
  import AnalysisProgress from '../../components/AnalysisProgress.svelte';
  import Alert from '../../components/Alert.svelte';
  import CameraCapture from '../../components/CameraCapture.svelte';
  import ImageUploader from '../../components/ImageUploader.svelte';
  import PhotoTips from '../../components/PhotoTips.svelte';
  import ResultPanel from '../../components/ResultPanel.svelte';
  import { QualityRejectedError, getDiseases, uploadPrediction } from '$lib/api';
  import {
    checkImageQuality, qualityErrorMessage, qualityValidationEnabled, validateFile, validateUploadSize
  } from '$lib/quality';
  import { prepareImageForUpload } from '$lib/image';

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

  // Kamera dalam aplikasi memakai getUserMedia, dan browser hanya
  // mengizinkannya pada localhost atau HTTPS. Di luar itu - misalnya saat
  // aplikasi dibuka dari HP lewat alamat IP di jaringan Wi-Fi - API tersebut
  // tidak tersedia sama sekali.
  //
  // Karena itu tombol "Ambil Foto" beralih ke kamera bawaan perangkat lewat
  // <input capture>, yang tetap bekerja pada koneksi biasa. Hasil akhirnya
  // sama: satu berkas foto yang siap dianalisis.
  let inAppCameraAvailable = false;

  /**
   * Kamera dibuka sebagai lapisan DI HALAMAN INI, bukan lewat perpindahan ke
   * halaman /scan.
   *
   * Sebelumnya foto harus menyeberang antar halaman lewat titipan sementara,
   * dan penyeberangan itulah sumber kegagalannya: begitu browser memuat ulang
   * halaman saat kamera terbuka, seluruh state hilang dan foto lenyap tanpa
   * pesan. Dengan kamera berada di komponen yang sama, foto hasil jepretan
   * langsung masuk ke state ini - tidak ada navigasi, tidak ada titipan, tidak
   * ada yang bisa hilang di tengah jalan.
   *
   * Halaman /scan tetap ada dan tetap berfungsi untuk yang membukanya langsung.
   */
  let showCamera = false;
  let cameraError = '';

  $: cameraStatus = cameraError ? 'Kamera perlu izin' : 'Kamera aktif';

  function openCamera() {
    cameraError = '';
    showCamera = true;
  }

  function closeCamera() {
    showCamera = false;
  }

  function handleCameraCapture(event) {
    showCamera = false;
    setFile(event.detail.file);
  }

  function handleCameraError(event) {
    cameraError = event.detail.message;
  }

  // Halaman di belakang lapisan kamera tidak boleh ikut tergulir.
  $: if (browser) {
    document.body.style.overflow = showCamera ? 'hidden' : '';
  }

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
      // Langkah "Menyiapkan foto" benar-benar mengerjakan sesuatu: foto kamera
      // HP diperkecil dulu supaya tidak melebihi batas unggah server dan tidak
      // lama dikirim lewat jaringan lapangan.
      const prepared = await prepareImageForUpload(file);

      const sizeCheck = validateUploadSize(prepared);
      if (!sizeCheck.ok) {
        errorMessage = sizeCheck.message;
        state = 'error';
        return;
      }
      await wait(200);

      if (qualityValidationEnabled) {
        state = 'checking_quality';
        stepIndex = 1;

        const quality = await checkImageQuality(prepared);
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
      // Foto yang dianalisis harus sama persis dengan yang diperiksa
      // kualitasnya, jadi keduanya memakai berkas hasil penyiapan yang sama.
      const response = await uploadPrediction(prepared);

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
    inAppCameraAvailable = Boolean(window.isSecureContext && navigator.mediaDevices?.getUserMedia);

    try {
      diseases = (await getDiseases()) ?? [];
    } catch {
      // Nama tampilan Top-3 punya cadangan dari mapping kelas, jadi kegagalan
      // di sini tidak perlu menghentikan alur identifikasi.
      diseases = [];
    }
  });

  onDestroy(() => {
    releasePreview();
    // Kunci gulir dilepas agar halaman lain tidak ikut terkunci kalau pengguna
    // berpindah saat kamera masih terbuka.
    if (browser) document.body.style.overflow = '';
  });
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
      {#if inAppCameraAvailable}
        <button class="button" type="button" on:click={openCamera}>
          <Camera size={20} /> Ambil Foto
        </button>
      {:else}
        <!-- Kamera bawaan perangkat. Bekerja tanpa HTTPS, jadi tetap dapat
             dipakai saat aplikasi diakses dari HP lewat jaringan lokal. -->
        <ImageUploader
          label="Ambil Foto"
          capture
          on:selected={(event) => setFile(event.detail.file)}
        />
      {/if}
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

<!-- Lapisan kamera. Tampilannya sama persis dengan layar /scan, tetapi berada
     di halaman ini sehingga foto hasil jepretan langsung dipakai. -->
{#if showCamera}
  <section class="scan-screen" aria-label="Pengambilan foto daun">
    <div class="scan-background">
      <CameraCapture
        fullscreen
        on:captured={handleCameraCapture}
        on:cameraerror={handleCameraError}
      />
    </div>

    <header class="scan-topbar">
      <button class="scan-back-button" type="button" on:click={closeCamera} aria-label="Tutup kamera">
        <ArrowLeft size={22} />
      </button>
      <div class="scan-title">
        <span>Ambil Foto Daun</span>
        <small>Posisikan satu daun di dalam bingkai</small>
      </div>
      <span class="scan-status-pill">{cameraStatus}</span>
    </header>
  </section>
{/if}
