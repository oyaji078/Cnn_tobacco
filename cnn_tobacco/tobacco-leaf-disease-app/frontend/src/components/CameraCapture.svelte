<script>
  import { createEventDispatcher, onDestroy, onMount, tick } from 'svelte';
  import { browser } from '$app/environment';
  import { Camera, RefreshCcw } from 'lucide-svelte';
  import ImageUploader from './ImageUploader.svelte';
  import ScanFrameOverlay from './ScanFrameOverlay.svelte';

  export let fullscreen = false;

  const dispatch = createEventDispatcher();

  let videoEl;
  let canvasEl;
  let stream = null;
  let facingMode = 'environment';
  let activeDeviceId = '';
  let videoDevices = [];
  let cameraReady = false;
  let switchingCamera = false;
  let mirrorPreview = false;
  let error = '';
  // Keterangan tambahan berisi langkah perbaikan yang bisa ditindaklanjuti.
  let errorHint = '';

  const baseVideoConstraints = {
    width: { ideal: 1280 },
    height: { ideal: 1600 }
  };

  async function refreshVideoDevices() {
    if (!navigator.mediaDevices?.enumerateDevices) return;
    try {
      const devices = await navigator.mediaDevices.enumerateDevices();
      videoDevices = devices.filter((device) => device.kind === 'videoinput');
    } catch {
      videoDevices = [];
    }
  }

  function updateActiveCameraState() {
    const [track] = stream?.getVideoTracks?.() ?? [];
    const settings = track?.getSettings?.() ?? {};
    if (settings.deviceId) activeDeviceId = settings.deviceId;
    if (settings.facingMode === 'user' || settings.facingMode === 'environment') {
      facingMode = settings.facingMode;
    }

    const activeDevice = videoDevices.find((device) => device.deviceId === activeDeviceId);
    mirrorPreview = facingMode === 'user' || /front|user|face|depan/i.test(activeDevice?.label ?? '');
  }

  function preferredDeviceForMode(mode) {
    if (videoDevices.length <= 1) return null;

    const labelPattern = mode === 'environment'
      ? /back|rear|environment|world|belakang/i
      : /front|user|face|depan/i;

    return (
      videoDevices.find((device) => device.deviceId !== activeDeviceId && labelPattern.test(device.label)) ??
      videoDevices[(Math.max(0, videoDevices.findIndex((device) => device.deviceId === activeDeviceId)) + 1) % videoDevices.length]
    );
  }

  // Kamera dicoba bertahap dari yang paling spesifik ke yang paling longgar.
  // Laptop yang hanya punya kamera depan menolak facingMode "environment",
  // dan sebagian browser juga menolak permintaan resolusi tertentu; percobaan
  // terakhir tanpa syarat apa pun membuat kamera tetap terbuka pada perangkat
  // seperti itu.
  async function openStream(attempts) {
    let lastError = null;
    for (const videoConstraints of attempts) {
      try {
        return await navigator.mediaDevices.getUserMedia({ video: videoConstraints, audio: false });
      } catch (attemptError) {
        lastError = attemptError;
        // Izin ditolak berlaku untuk seluruh situs, jadi percobaan berikutnya
        // pasti gagal juga. Berhenti supaya browser tidak diminta berkali-kali.
        if (attemptError?.name === 'NotAllowedError' || attemptError?.name === 'SecurityError') {
          throw attemptError;
        }
      }
    }
    throw lastError ?? new Error('Kamera tidak dapat dibuka.');
  }

  // describeCameraError menerjemahkan kegagalan menjadi sebab yang jelas.
  // Tanpa ini pengguna hanya melihat "kamera tidak bisa dibuka" dan tidak tahu
  // apakah masalahnya izin, perangkat, atau alamat situs yang dipakai.
  function describeCameraError(err) {
    switch (err?.name) {
      case 'NotAllowedError':
      case 'PermissionDeniedError':
        return {
          message: 'Izin kamera ditolak oleh browser.',
          hint: 'Klik ikon gembok di sebelah alamat situs, izinkan Kamera, lalu muat ulang halaman.'
        };
      case 'NotFoundError':
      case 'DevicesNotFoundError':
        return {
          message: 'Tidak ada kamera yang terdeteksi pada perangkat ini.',
          hint: 'Gunakan pilihan unggah gambar dari galeri.'
        };
      case 'NotReadableError':
      case 'TrackStartError':
        return {
          message: 'Kamera sedang dipakai aplikasi lain.',
          hint: 'Tutup aplikasi yang memakai kamera (misalnya Zoom, Meet, atau aplikasi Kamera), lalu coba lagi.'
        };
      case 'OverconstrainedError':
        return {
          message: 'Kamera pada perangkat ini tidak mendukung pengaturan yang diminta.',
          hint: 'Coba tekan tombol ganti kamera, atau gunakan unggah gambar dari galeri.'
        };
      default:
        return {
          message: 'Kamera tidak bisa dibuka.',
          hint: 'Coba muat ulang halaman, atau gunakan unggah gambar dari galeri.'
        };
    }
  }

  async function startCamera({ deviceId = '', mode = facingMode } = {}) {
    error = '';
    errorHint = '';
    cameraReady = false;
    stopCamera();
    await tick();

    // Browser hanya mengizinkan kamera pada koneksi aman: localhost atau
    // HTTPS. Dibuka lewat alamat IP biasa (http://192.168.x.x), navigator
    // .mediaDevices tidak ada sama sekali - dan itu bukan kesalahan aplikasi,
    // jadi sebabnya perlu dinyatakan apa adanya.
    if (!navigator.mediaDevices?.getUserMedia) {
      if (browser && !window.isSecureContext) {
        error = 'Kamera diblokir karena halaman ini dibuka lewat koneksi yang tidak aman.';
        errorHint =
          'Browser hanya mengizinkan kamera pada alamat localhost atau HTTPS. ' +
          `Halaman ini dibuka di ${window.location.origin}. ` +
          'Buka lewat http://localhost bila di komputer ini, atau jalankan run-tunnel.ps1 untuk mendapat alamat HTTPS bila memakai HP.';
      } else {
        error = 'Browser ini tidak mendukung akses kamera langsung.';
        errorHint = 'Gunakan pilihan unggah gambar dari galeri.';
      }
      dispatch('cameraerror', { message: error });
      return false;
    }

    try {
      const attempts = [];
      if (deviceId) {
        attempts.push({ ...baseVideoConstraints, deviceId: { exact: deviceId } });
      } else {
        attempts.push({ ...baseVideoConstraints, facingMode: { exact: mode } });
      }
      attempts.push({ ...baseVideoConstraints, facingMode: { ideal: mode } });
      attempts.push({ facingMode: { ideal: mode } });
      // Percobaan terakhir: kamera apa pun yang tersedia.
      attempts.push(true);

      stream = await openStream(attempts);
      videoEl.srcObject = stream;
      await videoEl.play();
      await refreshVideoDevices();
      updateActiveCameraState();
      cameraReady = true;
      return true;
    } catch (err) {
      const described = describeCameraError(err);
      error = described.message;
      errorHint = described.hint;
      dispatch('cameraerror', { message: error });
      return false;
    }
  }

  function stopCamera() {
    cameraReady = false;
    if (stream) {
      for (const track of stream.getTracks()) track.stop();
      stream = null;
    }
    if (videoEl) videoEl.srcObject = null;
  }

  async function switchCamera() {
    if (switchingCamera) return;

    switchingCamera = true;
    const previousDeviceId = activeDeviceId;
    const previousFacingMode = facingMode;
    const nextFacingMode = facingMode === 'environment' ? 'user' : 'environment';

    try {
      await refreshVideoDevices();
      const nextDevice = preferredDeviceForMode(nextFacingMode);
      facingMode = nextFacingMode;

      const switched = await startCamera({
        deviceId: nextDevice?.deviceId ?? '',
        mode: nextFacingMode
      });

      if (!switched && previousDeviceId) {
        facingMode = previousFacingMode;
        await startCamera({ deviceId: previousDeviceId, mode: previousFacingMode });
      }
    } finally {
      switchingCamera = false;
    }
  }

  function capturePhoto() {
    if (!videoEl || !canvasEl || !cameraReady) return;

    const width = videoEl.videoWidth || 1280;
    const height = videoEl.videoHeight || 1600;
    canvasEl.width = width;
    canvasEl.height = height;
    const context = canvasEl.getContext('2d');
    if (mirrorPreview) {
      context.translate(width, 0);
      context.scale(-1, 1);
    }
    context.drawImage(videoEl, 0, 0, width, height);

    canvasEl.toBlob(
      (blob) => {
        if (!blob) return;
        const file = new File([blob], `scan_${Date.now()}.jpg`, { type: 'image/jpeg' });
        dispatch('captured', { file });
      },
      'image/jpeg',
      0.92
    );
  }

  onMount(startCamera);
  onDestroy(stopCamera);
</script>

<section class="camera-shell" class:fullscreen-camera={fullscreen}>
  {#if error}
    <div class="camera-fallback">
      <div>
        <p class="eyebrow">Akses kamera</p>
        <h2>Kamera tidak dapat diakses</h2>
        <p>{error}</p>
        {#if errorHint}
          <p class="camera-error-hint">{errorHint}</p>
        {/if}
      </div>
      <div class="camera-fallback-actions">
        <!-- Kamera bawaan perangkat tidak memerlukan getUserMedia, sehingga
             tetap dapat dipakai meskipun kamera dalam aplikasi diblokir. -->
        <ImageUploader
          label="Ambil Foto"
          capture
          on:selected={(event) => dispatch('captured', { file: event.detail.file })}
        />
        <ImageUploader
          label="Pilih dari Galeri"
          variant="secondary"
          on:selected={(event) => dispatch('captured', { file: event.detail.file })}
        />
      </div>
      <button class="button ghost" type="button" on:click={startCamera}>Coba Lagi</button>
    </div>
  {:else}
    <div class="camera-preview">
      <video bind:this={videoEl} class:user-camera={mirrorPreview} playsinline autoplay muted></video>
      {#if fullscreen}
        <ScanFrameOverlay />
      {:else}
        <div class="camera-frame"></div>
        <p class="camera-instruction">Posisikan daun di dalam area frame</p>
      {/if}
    </div>
  {/if}

  <canvas bind:this={canvasEl} class="visually-hidden"></canvas>

  {#if !error}
  <div class="camera-actions" class:scanner-controls={fullscreen}>
    <button class="icon-button" type="button" on:click={switchCamera} disabled={switchingCamera} aria-label="Ganti kamera">
      <RefreshCcw size={22} />
    </button>
    <button class="capture-button" type="button" on:click={capturePhoto} disabled={!cameraReady || switchingCamera} aria-label="Ambil foto">
      <Camera size={30} />
    </button>
    <ImageUploader label="Galeri" variant="secondary" on:selected={(event) => dispatch('captured', { file: event.detail.file })} />
  </div>
  {/if}

  {#if !fullscreen && !error}
    <p class="camera-note">Akses kamera membutuhkan izin browser. Di beberapa HP, kamera hanya aktif pada localhost atau koneksi HTTPS.</p>
  {/if}
</section>
