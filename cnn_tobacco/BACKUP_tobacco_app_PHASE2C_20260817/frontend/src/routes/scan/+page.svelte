<script>
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { ArrowLeft } from 'lucide-svelte';
  import CameraCapture from '../../components/CameraCapture.svelte';
  import { setCapturedPhoto } from '$lib/stores/capture';

  /**
   * Layar pengambilan foto. Implementasi kamera lama dipertahankan apa adanya
   * (CameraCapture) karena sudah bekerja, termasuk ganti kamera depan/belakang
   * dan fallback unggah galeri saat izin kamera ditolak.
   *
   * Setelah foto diambil, file diteruskan ke /predict lewat store sementara
   * supaya pratinjau dan analisis berada di satu halaman.
   */
  let cameraError = '';

  $: statusLabel = cameraError ? 'Kamera perlu izin' : 'Kamera aktif';

  function handleCaptured(event) {
    setCapturedPhoto(event.detail.file);
    goto('/predict');
  }

  function handleCameraError(event) {
    cameraError = event.detail.message;
  }

  onMount(() => {
    const previousBodyOverflow = document.body.style.overflow;
    const previousHtmlOverflow = document.documentElement.style.overflow;
    const previousOverscroll = document.body.style.overscrollBehavior;

    document.body.style.overflow = 'hidden';
    document.documentElement.style.overflow = 'hidden';
    document.body.style.overscrollBehavior = 'none';

    return () => {
      document.body.style.overflow = previousBodyOverflow;
      document.documentElement.style.overflow = previousHtmlOverflow;
      document.body.style.overscrollBehavior = previousOverscroll;
    };
  });
</script>

<svelte:head>
  <title>Ambil Foto Daun — TobacClassify</title>
</svelte:head>

<section class="scan-screen" aria-label="Pengambilan foto daun">
  <div class="scan-background">
    <CameraCapture fullscreen on:captured={handleCaptured} on:cameraerror={handleCameraError} />
  </div>

  <header class="scan-topbar">
    <a class="scan-back-button" href="/predict" aria-label="Kembali ke halaman identifikasi">
      <ArrowLeft size={22} />
    </a>
    <div class="scan-title">
      <span>Ambil Foto Daun</span>
      <small>Posisikan satu daun di dalam bingkai</small>
    </div>
    <span class="scan-status-pill">{statusLabel}</span>
  </header>
</section>
