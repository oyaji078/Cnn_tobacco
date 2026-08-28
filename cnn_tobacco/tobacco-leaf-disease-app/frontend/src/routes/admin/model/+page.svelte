<script>
  import { onMount } from 'svelte';
  import { Cpu, Download, Layers, Microscope, Sprout } from 'lucide-svelte';
  import Alert from '../../../components/Alert.svelte';
  import StatCard from '../../../components/admin/StatCard.svelte';
  import { downloadAdminCsv, getFieldMetrics, getModelVersions, getTrainingRuns } from '$lib/api';
  import { CLASS_COUNT, MODEL_CLASSES, fallbackLabel } from '$lib/classes';
  import { NOT_AVAILABLE, formatDate, formatNumber, formatPercent } from '$lib/format';
  import { adminContext, adminRequest } from '$lib/stores/admin';

  let versions = [];
  let runs = [];
  let field = null;
  let loading = true;
  let error = '';
  let downloadError = '';

  async function load() {
    const result = await adminRequest(() =>
      Promise.all([getModelVersions(), getTrainingRuns(), getFieldMetrics()])
    );
    loading = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }
    versions = result.data[0] ?? [];
    runs = result.data[1] ?? [];
    field = result.data[2] ?? null;
  }

  async function download(path, filename) {
    downloadError = '';
    const result = await adminRequest(() => downloadAdminCsv(path, filename));
    if (result.error) downloadError = result.error;
  }

  // Metrik yang tidak terdefinisi dikirim backend sebagai null. Null berarti
  // belum dapat dihitung, bukan nol.
  const percentOrUnavailable = (value) =>
    value === null || value === undefined ? null : formatPercent(value, 2);

  $: fieldHasData = (field?.sample_count ?? 0) > 0;
  $: classLabelOf = (className) => fallbackLabel(className);

  $: modelInfo = $adminContext.modelInfo;
  $: health = $adminContext.health;
  $: modelReady = modelInfo?.model_ready ?? health?.model_ready;

  // Baris versi yang cocok dengan model yang sedang dilayani backend.
  $: activeVersion =
    versions.find((item) => item.version === modelInfo?.model_version) ?? null;

  // Metrik hanya ditampilkan kalau memang ada nilainya. Nilai 0 pada database
  // berarti belum diisi (baris seed dibuat dengan status pending_training),
  // bukan performa nol, jadi tetap ditampilkan sebagai belum tersedia.
  const metric = (value) => (Number(value) > 0 ? formatPercent(value, 2) : null);

  $: latestRun = runs.length > 0 ? runs[0] : null;

  onMount(load);
</script>

<div class="stack lg">
  <header class="page-header">
    <h1>Model AI</h1>
    <p class="page-subtitle">Informasi model yang sedang digunakan untuk inference.</p>
  </header>

  {#if error}<Alert tone="error">{error}</Alert>{/if}

  <section class="grid two">
    <StatCard
      icon={Cpu}
      label="Status model"
      value={modelReady === undefined ? null : modelReady ? 'Siap digunakan' : 'Belum siap'}
      text
      note={health?.model_error || ''}
    />
    <StatCard icon={Layers} label="Jumlah kelas" value={CLASS_COUNT} note="Mapping tetap, tidak dapat diubah" />
  </section>

  <section class="card">
    <div class="card-head">
      <h2>Spesifikasi model</h2>
    </div>

    <dl class="meta-list">
      <div class="meta-item">
        <dt>Arsitektur</dt>
        <dd>{modelInfo?.model_name || NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Versi</dt>
        <dd>{modelInfo?.model_version || NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Format</dt>
        <dd>{activeVersion?.format?.toUpperCase() || NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Berkas model</dt>
        <dd class="result-class-code">{modelInfo?.model_path || NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Input tensor</dt>
        <dd class="result-class-code">{modelInfo?.input_name || NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Output tensor</dt>
        <dd class="result-class-code">{modelInfo?.output_name || NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Jumlah kelas</dt>
        <dd>{modelInfo?.classes?.length ?? CLASS_COUNT}</dd>
      </div>
      <div class="meta-item">
        <dt>Ambang keyakinan</dt>
        <dd>
          {modelInfo?.confidence_threshold !== undefined
            ? formatPercent(modelInfo.confidence_threshold, 0)
            : NOT_AVAILABLE}
        </dd>
      </div>
      <div class="meta-item">
        <dt>Tanggal aktivasi</dt>
        <dd>{activeVersion?.created_at ? formatDate(activeVersion.created_at) : NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Status versi</dt>
        <dd>{activeVersion?.status || NOT_AVAILABLE}</dd>
      </div>
    </dl>
  </section>

  <section class="card">
    <div class="card-head">
      <div>
        <h2><Microscope size={18} /> Evaluasi Internal</h2>
        <p class="muted small chart-subtitle">
          Hasil pengujian terhadap dataset resmi, diambil dari data yang tersimpan di database.
          Tidak ada angka yang ditulis tetap di antarmuka.
        </p>
      </div>
    </div>

    <dl class="meta-list">
      <div class="meta-item">
        <dt>Accuracy</dt>
        <dd>{metric(activeVersion?.accuracy ?? latestRun?.accuracy) || NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Macro Precision</dt>
        <dd>{NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Macro Recall</dt>
        <dd>{metric(activeVersion?.recall_average) || NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Macro F1</dt>
        <dd>{metric(activeVersion?.macro_f1 ?? latestRun?.macro_f1) || NOT_AVAILABLE}</dd>
      </div>
    </dl>
  </section>

  <!-- Evaluasi lapangan sengaja dipisah dari evaluasi internal: keduanya
       menjawab pertanyaan berbeda dan tidak boleh dibaca sebagai satu angka. -->
  <section class="card">
    <div class="card-head">
      <div>
        <h2><Sprout size={18} /> Evaluasi Lapangan</h2>
        <p class="muted small chart-subtitle">
          Dihitung dari prediksi nyata yang labelnya sudah dikonfirmasi ahli/penyuluh. Tinjauan
          admin biasa tidak ikut dihitung.
        </p>
      </div>
    </div>

    {#if loading}
      <p class="muted">Memuat evaluasi lapangan...</p>
    {:else if !field}
      <p class="muted small">{NOT_AVAILABLE}</p>
    {:else}
      <div class="grid two" style="margin-bottom: 16px">
        <StatCard
          label="Data Terverifikasi Ahli"
          value={formatNumber(field.sample_count)}
          note={`n = ${field.sample_count} sampel · dari ${formatNumber(field.total_predictions)} prediksi tersimpan`}
        />
        <StatCard
          label="Accuracy Lapangan"
          value={percentOrUnavailable(field.accuracy)}
          note={fieldHasData ? `dihitung dari n = ${field.sample_count}` : 'Belum cukup data'}
        />
        <!-- Macro utama selalu enam kelas, supaya sebanding dengan evaluasi
             internal. Macro kelas teramati ditampilkan terpisah dan diberi
             label eksplisit agar keduanya tidak tertukar. -->
        <StatCard
          label="Macro F1 (6 kelas)"
          value={percentOrUnavailable(field.macro_fixed_6?.f1)}
          note={fieldHasData
            ? 'Rata-rata atas seluruh 6 kelas model'
            : 'Belum cukup data'}
        />
        <StatCard
          label="Penyakit Terbaca Sehat"
          value={fieldHasData ? formatNumber(field.disease_as_healthy?.total ?? 0) : null}
          note="Kekeliruan yang paling merugikan petani"
        />
      </div>

      {#if field.evaluation_status === 'no_data'}
        <Alert tone="warn" title="Belum cukup data terverifikasi ahli">
          Belum ada prediksi yang labelnya dikonfirmasi ahli/penyuluh, sehingga performa lapangan
          belum dapat dihitung. Tandai verifikasi sebagai dikonfirmasi ahli pada halaman Riwayat
          Prediksi untuk mulai mengumpulkan data ini.
        </Alert>
      {:else if field.evaluation_status === 'preliminary'}
        <Alert tone="warn" title="Data lapangan masih terbatas">
          Dihitung dari n = {field.sample_count} sampel, dan baru
          {field.classes_represented} dari {field.classes.length} kelas yang terwakili.
          {#if field.classes_represented < field.classes.length}
            <strong>Data belum mencakup seluruh kelas.</strong>
          {/if}
          Target dashboard {field.target_per_class} sampel per kelas; kelas yang belum memenuhi:
          {field.classes_below_target.map(classLabelOf).join(', ')}.
        </Alert>

        <div class="card soft" style="margin-top: 12px">
          <p class="small">
            <strong>Macro F1 kelas teramati:</strong>
            {percentOrUnavailable(field.macro_observed?.f1) ?? '—'}
            {#if field.macro_observed?.class_count}
              <span class="muted">
                (rata-rata atas {field.macro_observed.class_count} kelas:
                {field.macro_observed.classes.map(classLabelOf).join(', ')})
              </span>
            {/if}
          </p>
          <p class="muted tiny" style="margin-top: 6px">
            Angka ini hanya membantu membaca kohort lapangan yang belum mewakili seluruh kelas.
            Untuk pelaporan dan perbandingan dengan evaluasi internal, gunakan Macro F1 (6 kelas).
          </p>
        </div>
      {/if}

      {#if fieldHasData}
        <hr class="divider" />

        <h3 class="section-title">Ringkasan macro</h3>
        <div class="table-wrap">
          <table>
            <thead>
              <tr><th>Cakupan</th><th>Precision</th><th>Recall</th><th>F1</th><th>Kelas</th></tr>
            </thead>
            <tbody>
              <tr>
                <td><strong>6 kelas model</strong> <span class="muted tiny">(utama)</span></td>
                <td class="mono-num">{percentOrUnavailable(field.macro_fixed_6?.precision) ?? '—'}</td>
                <td class="mono-num">{percentOrUnavailable(field.macro_fixed_6?.recall) ?? '—'}</td>
                <td class="mono-num">{percentOrUnavailable(field.macro_fixed_6?.f1) ?? '—'}</td>
                <td class="mono-num">{field.macro_fixed_6?.class_count ?? 0}</td>
              </tr>
              <tr>
                <td>Kelas teramati <span class="muted tiny">(pelengkap)</span></td>
                <td class="mono-num">{percentOrUnavailable(field.macro_observed?.precision) ?? '—'}</td>
                <td class="mono-num">{percentOrUnavailable(field.macro_observed?.recall) ?? '—'}</td>
                <td class="mono-num">{percentOrUnavailable(field.macro_observed?.f1) ?? '—'}</td>
                <td class="mono-num">{field.macro_observed?.class_count ?? 0}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <p class="muted tiny" style="margin-top: 8px">
          Macro 6 kelas menghitung seluruh kelas model, termasuk yang belum punya sampel lapangan,
          sehingga sebanding dengan evaluasi internal. Macro kelas teramati hanya menghitung kelas
          yang sudah muncul pada label ahli. Keduanya bukan angka yang sama.
        </p>

        <hr class="divider" />

        <h3 class="section-title">Rincian per kelas</h3>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Kelas</th><th>Sampel</th><th>Precision</th><th>Recall</th><th>F1</th>
                <th>TP</th><th>FP</th><th>FN</th>
              </tr>
            </thead>
            <tbody>
              {#each field.per_class as entry (entry.class)}
                <tr>
                  <td>{classLabelOf(entry.class)}</td>
                  <td class="mono-num">{entry.support}</td>
                  <td class="mono-num">{percentOrUnavailable(entry.precision) ?? '—'}</td>
                  <td class="mono-num">{percentOrUnavailable(entry.recall) ?? '—'}</td>
                  <td class="mono-num">{percentOrUnavailable(entry.f1) ?? '—'}</td>
                  <td class="mono-num">{entry.true_positive}</td>
                  <td class="mono-num">{entry.false_positive}</td>
                  <td class="mono-num">{entry.false_negative}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <p class="muted tiny" style="margin-top: 8px">
          Tanda — berarti nilainya belum dapat dihitung, bukan bernilai nol.
        </p>

        <hr class="divider" />

        <h3 class="section-title">Confusion matrix lapangan</h3>
        <div class="table-wrap">
          <table class="matrix-table">
            <thead>
              <tr>
                <th>Aktual \ Prediksi</th>
                {#each field.classes as className}
                  <th>{classLabelOf(className)}</th>
                {/each}
              </tr>
            </thead>
            <tbody>
              {#each field.confusion_matrix as row, rowIndex}
                <tr>
                  <th scope="row">{classLabelOf(field.classes[rowIndex])}</th>
                  {#each row as cell, columnIndex}
                    <td class="mono-num" class:matrix-hit={rowIndex === columnIndex && cell > 0}>
                      {cell}
                    </td>
                  {/each}
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <p class="muted tiny" style="margin-top: 8px">
          Baris = label aktual dari ahli, kolom = prediksi AI. Diagonal berarti prediksi tepat.
        </p>
      {/if}

      {#if (field.out_of_scope_count ?? 0) > 0}
        <hr class="divider" />
        <h3 class="section-title">Di Luar 6 Kelas</h3>
        <p class="small">
          {field.out_of_scope_count} gambar dinilai ahli berada di luar cakupan model. Tidak ikut
          dihitung pada accuracy karena bukan salah satu kelas model.
        </p>
        <ul class="small" style="margin-top: 8px">
          {#each Object.entries(field.out_of_scope_predictions ?? {}) as [className, total]}
            <li>Diprediksi sebagai {classLabelOf(className)}: {total}</li>
          {/each}
        </ul>
      {/if}

      <hr class="divider" />
      <div class="button-row inline">
        <button
          class="button secondary small"
          type="button"
          on:click={() => download('/api/admin/model/field-evaluation.csv', 'field-evaluation.csv')}
        >
          <Download size={15} /> Unduh Data Evaluasi
        </button>
        <button
          class="button ghost small"
          type="button"
          on:click={() =>
            download('/api/admin/model/retraining-candidates.csv', 'retraining-candidates.csv')}
        >
          <Download size={15} /> Unduh Kandidat Retraining
        </button>
      </div>
      {#if downloadError}
        <div style="margin-top: 10px"><Alert tone="error">{downloadError}</Alert></div>
      {/if}
      <p class="muted tiny" style="margin-top: 8px">
        Kandidat retraining hanya memuat sampel berlabel ahli dengan kelas di dalam enam kelas
        model. Berkas ini belum menjadi dataset training dan masih perlu ditinjau manual.
      </p>
    {/if}
  </section>

  <section class="card">
    <div class="card-head">
      <h2>Mapping kelas</h2>
    </div>
    <div class="table-wrap">
      <table class="data-table mapping-table">
        <thead>
          <tr><th>Index</th><th>Nama kelas</th></tr>
        </thead>
        <tbody>
          {#each MODEL_CLASSES as klass (klass.name)}
            <tr>
              <td data-label="Index">{klass.index}</td>
              <td data-label="Nama kelas" class="result-class-code">{klass.name}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>

  <section class="card">
    <div class="card-head">
      <h2>Riwayat versi model</h2>
    </div>

    {#if loading}
      <p class="muted">Memuat...</p>
    {:else if versions.length === 0}
      <p class="muted small">Belum ada data versi model tersimpan.</p>
    {:else}
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th>Versi</th><th>Format</th><th>Status</th><th>Accuracy</th><th>Macro F1</th></tr>
          </thead>
          <tbody>
            {#each versions as item (item.id)}
              <tr>
                <td data-label="Versi">{item.version || NOT_AVAILABLE}</td>
                <td data-label="Format">{item.format?.toUpperCase() || NOT_AVAILABLE}</td>
                <td data-label="Status">{item.status || NOT_AVAILABLE}</td>
                <td data-label="Accuracy">{metric(item.accuracy) || NOT_AVAILABLE}</td>
                <td data-label="Macro F1">{metric(item.macro_f1) || NOT_AVAILABLE}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>

  <section class="card">
    <div class="card-head">
      <h2>Training runs</h2>
    </div>

    {#if loading}
      <p class="muted">Memuat...</p>
    {:else if runs.length === 0}
      <p class="muted small">Belum ada metadata training run tersimpan di database.</p>
    {:else}
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th>Model</th><th>Backbone</th><th>Status</th><th>Accuracy</th><th>Macro F1</th></tr>
          </thead>
          <tbody>
            {#each runs as item (item.id)}
              <tr>
                <td data-label="Model">{item.model_name || NOT_AVAILABLE}</td>
                <td data-label="Backbone">{item.backbone || NOT_AVAILABLE}</td>
                <td data-label="Status">{item.status || NOT_AVAILABLE}</td>
                <td data-label="Accuracy">{metric(item.accuracy) || NOT_AVAILABLE}</td>
                <td data-label="Macro F1">{metric(item.macro_f1) || NOT_AVAILABLE}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>
</div>
