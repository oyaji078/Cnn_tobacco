<script>
  import { createEventDispatcher, onDestroy, onMount, tick } from 'svelte';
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

  async function openStream(videoConstraints, fallbackConstraints = null) {
    try {
      return await navigator.mediaDevices.getUserMedia({
        video: videoConstraints,
        audio: false
      });
    } catch (primaryError) {
      if (!fallbackConstraints) throw primaryError;
      return navigator.mediaDevices.getUserMedia({
        video: fallbackConstraints,
        audio: false
      });
    }
  }

  async function startCamera({ deviceId = '', mode = facingMode } = {}) {
    error = '';
    cameraReady = false;
    stopCamera();
    await tick();

    if (!navigator.mediaDevices?.getUserMedia) {
      error = 'Browser tidak mendukung akses kamera langsung. Gunakan unggah gambar dari galeri.';
      dispatch('cameraerror', { message: error });
      return;
    }

    try {
      const videoConstraints = {
        ...baseVideoConstraints,
        ...(deviceId ? { deviceId: { exact: deviceId } } : { facingMode: { exact: mode } })
      };
      const fallbackConstraints = {
        ...baseVideoConstraints,
        ...(deviceId ? { facingMode: { ideal: mode } } : { facingMode: { ideal: mode } })
      };

      stream = await openStream(videoConstraints, fallbackConstraints);
      videoEl.srcObject = stream;
      await videoEl.play();
      await refreshVideoDevices();
      updateActiveCameraState();
      cameraReady = true;
      return true;
    } catch (err) {
      error = 'Kamera tidak bisa dibuka. Izinkan akses kamera atau gunakan unggah gambar.';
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
      </div>
      <div class="camera-fallback-actions">
        <ImageUploader label="Unggah Gambar" variant="secondary" on:selected={(event) => dispatch('captured', { file: event.detail.file })} />
        <button class="button" type="button" on:click={startCamera}>Coba Lagi</button>
      </div>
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
