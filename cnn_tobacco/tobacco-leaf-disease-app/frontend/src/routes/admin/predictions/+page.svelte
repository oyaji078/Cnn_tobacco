<script>
  import { onMount } from 'svelte';
  import { CircleCheck, FileImage, Inbox, RefreshCw, Send, Trash2, WifiOff, X } from 'lucide-svelte';
  import Alert from '../../../components/Alert.svelte';
  import ResultStatusBadge from '../../../components/ResultStatusBadge.svelte';
  import StateBlock from '../../../components/StateBlock.svelte';
  import { deleteAdminPrediction, getAdminPredictions, storageUrl, submitFeedback } from '$lib/api';
  import { historyStatus, topPredictions } from '$lib/analysis';
  import { ACTUAL_LABEL_OPTIONS, MODEL_CLASSES, fallbackLabel } from '$lib/classes';
  import { NOT_AVAILABLE, formatDate, formatDateTime, formatPercent, formatTime } from '$lib/format';
  import { adminRequest } from '$lib/stores/admin';

  let items = [];
  let loading = true;
  let error = '';
  let selected = null;

  let filterClass = 'all';
  let filterStatus = 'all';

  let actualLabel = '';
  let verificationNote = '';
  // Default sengaja false: meninjau sebagai admin bukan berarti label sudah
  // dikonfirmasi ahli.
  let validatedByExpert = false;
  let sending = false;
  let sendError = '';
  let sendNotice = '';
  let deleting = false;

  // Status verifikasi kini datang dari server, jadi tetap sama setelah halaman
  // dimuat ulang. Nilainya dihitung backend, bukan frontend.
  const VERIFICATION_LABELS = {
    unverified: 'Belum Diverifikasi',
    confirmed: 'Terkonfirmasi',
    incorrect: 'Salah Prediksi',
    out_of_scope: 'Di Luar 6 Kelas',
    // Baris riwayat lama yang prediksi aslinya tidak tersimpan, sehingga
    // benar/salahnya model tidak dapat ditentukan.
    indeterminate: 'Tidak Dapat Dibandingkan'
  };

  const VERIFICATION_TONES = {
    unverified: 'neutral',
    confirmed: 'success',
    incorrect: 'danger',
    out_of_scope: 'warn',
    indeterminate: 'neutral'
  };

  async function load() {
    loading = true;
    error = '';
    const result = await adminRequest(() => getAdminPredictions());
    loading = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }
    items = result.data ?? [];

    // Detail yang sedang terbuka ikut disegarkan supaya status yang tampil
    // selalu berasal dari data server terbaru.
    if (selected) {
      selected = items.find((item) => item.id === selected.id) ?? null;
    }
  }

  function labelOf(item) {
    const className = item?.model_prediction || item?.predicted_class;
    if (!className || className === 'unknown') return 'Tidak tersimpan';
    return item.display_name || fallbackLabel(className);
  }

  function verificationLabel(item) {
    return VERIFICATION_LABELS[item?.verification_status] ?? VERIFICATION_LABELS.unverified;
  }

  function verificationTone(item) {
    return VERIFICATION_TONES[item?.verification_status] ?? 'neutral';
  }

  function openDetail(item) {
    selected = item;
    actualLabel = item.latest_feedback?.correct_label ?? '';
    verificationNote = item.latest_feedback?.user_note ?? '';
    validatedByExpert = item.latest_feedback?.is_validated_by_expert ?? false;
    sendError = '';
    sendNotice = '';
  }

  function closeDetail() {
    selected = null;
    sendError = '';
    sendNotice = '';
  }

  // Top-3 dibangun dari probabilities yang tersimpan bersama prediksi.
  $: detailTop = topPredictions(selected?.probabilities, (className) => fallbackLabel(className), 3);

  async function sendVerification() {
    if (!selected || !actualLabel) {
      sendError = 'Pilih label aktual terlebih dahulu.';
      return;
    }

    sending = true;
    sendError = '';
    sendNotice = '';
    const result = await adminRequest(() =>
      submitFeedback({
        predictionId: selected.id,
        correctLabel: actualLabel,
        userNote: verificationNote,
        isValidatedByExpert: validatedByExpert
      })
    );
    sending = false;
    if (result.unauthorized) return;
    if (result.error) {
      sendError = result.error;
      return;
    }

    sendNotice = 'Verifikasi tersimpan.';
    // Muat ulang dari server supaya status yang ditampilkan benar-benar hasil
    // pembacaan data tersimpan, bukan tebakan frontend.
    await load();
  }

  // Penghapusan tidak dapat dibatalkan, jadi selalu dikonfirmasi lebih dulu
  // dan konfirmasinya menyebut apa saja yang ikut terhapus.
  async function removePrediction() {
    if (!selected) return;

    const label = labelOf(selected);
    const verifications = selected.latest_feedback ? ' beserta seluruh catatan verifikasinya' : '';
    const message =
      `Hapus hasil identifikasi #${selected.id} (${label})${verifications}?\n\n` +
      'Foto dan visualisasinya ikut dihapus permanen. Tindakan ini tidak dapat dibatalkan.';
    if (!confirm(message)) return;

    deleting = true;
    sendError = '';
    sendNotice = '';
    const result = await adminRequest(() => deleteAdminPrediction(selected.id));
    deleting = false;
    if (result.unauthorized) return;
    if (result.error) {
      sendError = result.error;
      return;
    }

    closeDetail();
    await load();
  }

  $: filtered = items.filter((item) => {
    const className = item.model_prediction || item.predicted_class;
    if (filterClass !== 'all' && className !== filterClass) return false;
    if (filterStatus !== 'all' && (item.verification_status || 'unverified') !== filterStatus) return false;
    return true;
  });

  onMount(load);
</script>

<svelte:window on:keydown={(event) => selected && event.key === 'Escape' && closeDetail()} />

<div class="stack lg">
  <header class="page-header">
    <h1>Riwayat Prediksi</h1>
    <p class="page-subtitle">
      Seluruh hasil identifikasi yang tersimpan, beserta pengiriman label aktual untuk verifikasi.
    </p>
  </header>

  <section class="card">
    <div class="card-head">
      <h2>Filter</h2>
      <button class="button ghost small" type="button" on:click={load} disabled={loading}>
        <RefreshCw size={15} /> Muat ulang
      </button>
    </div>

    <div class="filter-bar">
      <label class="field">
        <span>Kelas prediksi</span>
        <select bind:value={filterClass}>
          <option value="all">Semua kelas</option>
          {#each MODEL_CLASSES as item (item.name)}
            <option value={item.name}>{item.label}</option>
          {/each}
          <option value="unknown">Belum dapat ditentukan</option>
        </select>
      </label>

      <label class="field">
        <span>Status verifikasi</span>
        <select bind:value={filterStatus}>
          <option value="all">Semua status</option>
          <option value="unverified">Belum Diverifikasi</option>
          <option value="confirmed">Terkonfirmasi</option>
          <option value="incorrect">Salah Prediksi</option>
          <option value="out_of_scope">Di Luar 6 Kelas</option>
          <option value="indeterminate">Tidak Dapat Dibandingkan</option>
        </select>
      </label>

      <div class="field">
        <span>Ringkasan</span>
        <p class="muted small">{filtered.length} dari {items.length} hasil ditampilkan.</p>
      </div>
    </div>
  </section>

  {#if error}
    <StateBlock tone="error" icon={WifiOff} title="Data gagal dimuat" text={error}>
      <button class="button" type="button" on:click={load}>Coba Lagi</button>
    </StateBlock>
  {:else if loading}
    <p class="muted">Memuat riwayat prediksi...</p>
  {:else if items.length === 0}
    <StateBlock icon={Inbox} title="Belum ada hasil yang perlu diverifikasi." />
  {:else if filtered.length === 0}
    <StateBlock icon={Inbox} title="Tidak ada hasil yang cocok dengan filter." />
  {:else}
    <section class="card flush">
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Thumbnail</th>
              <th>Tanggal</th>
              <th>Prediksi</th>
              <th>Confidence</th>
              <th>Status</th>
              <th>Aksi</th>
            </tr>
          </thead>
          <tbody>
            {#each filtered as item (item.id)}
              <tr>
                <td data-label="Thumbnail">
                  {#if item.image_path}
                    <img
                      class="row-thumb"
                      src={storageUrl(item.image_path)}
                      alt="Foto daun yang diidentifikasi"
                      loading="lazy"
                    />
                  {:else}
                    <span class="row-thumb placeholder"><FileImage size={17} /></span>
                  {/if}
                </td>
                <td data-label="Tanggal">
                  {formatDate(item.created_at)}<br />
                  <span class="muted tiny">{formatTime(item.created_at)}</span>
                </td>
                <td data-label="Prediksi">{labelOf(item)}</td>
                <td data-label="Confidence" class="mono-num">{formatPercent(item.confidence, 2)}</td>
                <td data-label="Status" class="stack-cell">
                  <ResultStatusBadge status={historyStatus(item)} />
                  <span class={`pill ${verificationTone(item)}`} style="margin-top: 6px">
                    {#if item.verification_status === 'confirmed'}<CircleCheck size={13} />{/if}
                    {verificationLabel(item)}
                  </span>
                  {#if item.latest_feedback?.is_validated_by_expert}
                    <span class="pill success tiny" style="margin-top: 4px">Dikonfirmasi ahli</span>
                  {/if}
                </td>
                <td data-label="Aksi">
                  <button class="button ghost small" type="button" on:click={() => openDetail(item)}>
                    Detail
                  </button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  {/if}
</div>

{#if selected}
  <div class="modal-layer">
    <button class="modal-backdrop" type="button" aria-label="Tutup detail" on:click={closeDetail}></button>

    <div class="modal" role="dialog" aria-modal="true" aria-label="Detail prediksi">
      <div class="modal-head">
        <div>
          <p class="eyebrow">Detail prediksi #{selected.id}</p>
          <h2>{labelOf(selected)}</h2>
        </div>
        <button class="icon-button" type="button" aria-label="Tutup" on:click={closeDetail}>
          <X size={18} />
        </button>
      </div>

      <div class="stack">
        {#if selected.image_path}
          <div>
            <p class="field-label">Foto asli</p>
            <img
              class="preview-stage"
              style="display: block; object-fit: contain"
              src={storageUrl(selected.image_path)}
              alt="Foto asli yang diunggah"
            />
          </div>
        {/if}

        <dl class="meta-list">
          <div class="meta-item">
            <dt>Prediksi AI</dt>
            <dd>
              {labelOf(selected)}
              {#if selected.model_prediction}
                <span class="result-class-code">({selected.model_prediction})</span>
              {/if}
            </dd>
          </div>
          <div class="meta-item">
            <dt>Confidence</dt>
            <dd class="mono-num">{formatPercent(selected.confidence, 2)}</dd>
          </div>
          <div class="meta-item">
            <dt>Status keyakinan</dt>
            <dd><ResultStatusBadge status={historyStatus(selected)} /></dd>
          </div>
          <div class="meta-item">
            <dt>Status verifikasi</dt>
            <dd><span class={`pill ${verificationTone(selected)}`}>{verificationLabel(selected)}</span></dd>
          </div>
          <div class="meta-item">
            <dt>Tingkat konfirmasi</dt>
            <dd>
              {#if !selected.latest_feedback}
                <span class="muted">Belum ada penilaian</span>
              {:else if selected.latest_feedback.is_validated_by_expert}
                <span class="pill success">Dikonfirmasi ahli/penyuluh</span>
              {:else}
                <span class="pill neutral">Tinjauan admin</span>
              {/if}
            </dd>
          </div>
          <div class="meta-item">
            <dt>Top 3 probabilitas</dt>
            <dd>
              {#if detailTop.length > 0}
                <ol class="top-list" style="margin-top: 4px">
                  {#each detailTop as entry, index (entry.className)}
                    <li class="top-row" class:lead={index === 0}>
                      <span class="top-rank">{index + 1}</span>
                      <span class="top-name">{entry.label}</span>
                      <span class="top-value">{formatPercent(entry.value, 2)}</span>
                      <span class="top-track">
                        <span style={`width: ${Math.max(0, Math.min(100, entry.value * 100))}%`}></span>
                      </span>
                    </li>
                  {/each}
                </ol>
              {:else}
                <span class="muted">Top-3 tidak tersedia untuk prediksi lama.</span>
              {/if}
            </dd>
          </div>
          <div class="meta-item">
            <dt>Waktu</dt>
            <dd>{formatDateTime(selected.created_at)}</dd>
          </div>
          <div class="meta-item">
            <dt>Versi model</dt>
            <dd>{selected.model_version || NOT_AVAILABLE}</dd>
          </div>
          <div class="meta-item">
            <dt>Dikonfirmasi oleh</dt>
            <dd>
              {#if selected.latest_feedback?.verified_by}
                {selected.latest_feedback.verified_by.name || selected.latest_feedback.verified_by.email}
                <span class="muted tiny">({selected.latest_feedback.verified_by.email})</span>
              {:else}
                <span class="muted">Belum diverifikasi</span>
              {/if}
            </dd>
          </div>
          {#if selected.latest_feedback}
            <div class="meta-item">
              <dt>Verifikasi terakhir</dt>
              <dd>{formatDateTime(selected.latest_feedback.created_at)}</dd>
            </div>
          {/if}
        </dl>

        {#if selected.legacy_prediction_unrecoverable}
          <Alert tone="warn" title="Prediksi lama tidak tersimpan lengkap">
            Baris ini dibuat sebelum sistem menyimpan kelas asli model, sehingga benar atau salahnya
            prediksi tidak dapat ditentukan. Label aktual tetap dapat dicatat untuk keperluan
            evaluasi berikutnya.
          </Alert>
        {/if}

        <hr class="divider" />

        <div class="stack">
          <label class="field">
            <span>Label aktual</span>
            <select bind:value={actualLabel}>
              <option value="">Pilih label aktual</option>
              {#each ACTUAL_LABEL_OPTIONS as option (option.value)}
                <option value={option.value}>{option.label}</option>
              {/each}
            </select>
          </label>

          <label class="field">
            <span>Catatan verifikasi</span>
            <textarea
              rows="3"
              bind:value={verificationNote}
              placeholder="Catatan opsional, misalnya kondisi lapangan saat foto diambil."
            ></textarea>
          </label>

          <label class="checkbox-row" class:checked={validatedByExpert}>
            <input type="checkbox" bind:checked={validatedByExpert} />
            <span>Label ini telah dikonfirmasi oleh ahli/penyuluh</span>
          </label>

          {#if sendError}
            <Alert tone="error">{sendError}</Alert>
          {/if}

          {#if sendNotice}
            <Alert tone="success">{sendNotice}</Alert>
          {/if}

          {#if selected.latest_feedback}
            <p class="muted tiny">
              Mengirim ulang akan mencatat penilaian baru. Penilaian sebelumnya tetap tersimpan
              sebagai jejak audit.
            </p>
          {/if}

          <button class="button" type="button" on:click={sendVerification} disabled={sending}>
            <Send size={16} />
            {sending ? 'Mengirim...' : 'Kirim Verifikasi'}
          </button>
        </div>

        <hr class="divider" />

        <!-- Penghapusan diletakkan paling bawah dan terpisah dari aksi lain,
             supaya tidak tertekan tanpa sengaja. -->
        <div>
          <p class="field-label">Hapus hasil identifikasi</p>
          <p class="muted tiny" style="margin-bottom: 10px">
            Baris riwayat, seluruh catatan verifikasi, serta foto dan visualisasinya akan dihapus
            permanen. Tindakan ini tidak dapat dibatalkan.
          </p>
          <button class="button danger" type="button" on:click={removePrediction} disabled={deleting}>
            <Trash2 size={16} />
            {deleting ? 'Menghapus...' : 'Hapus Hasil Ini'}
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}
