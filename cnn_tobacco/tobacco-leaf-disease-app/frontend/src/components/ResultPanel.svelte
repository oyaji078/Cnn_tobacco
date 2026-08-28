<script>
  import { createEventDispatcher } from 'svelte';
  import {
    BookOpen, Camera, FileText, Leaf, Lightbulb, Pill, RotateCcw, Stethoscope, Wrench
  } from 'lucide-svelte';
  import Accordion from './Accordion.svelte';
  import Alert from './Alert.svelte';
  import HeatmapOverlay from './HeatmapOverlay.svelte';
  import MedicineList from './MedicineList.svelte';
  import ResultStatusBadge from './ResultStatusBadge.svelte';
  import TopPredictions from './TopPredictions.svelte';
  import {
    LOW_CONFIDENCE_WARNING, canShowTreatment, hasClassInfo, meterTone, resultStatus, topPredictions
  } from '$lib/analysis';
  import { fallbackLabel, isHealthyClass } from '$lib/classes';
  import { formatPercent } from '$lib/format';

  /** Response mentah dari POST /api/predict. */
  export let result = null;
  /** Preview lokal foto yang dianalisis (blob URL). */
  export let previewUrl = '';
  /** Daftar kelas dari /api/diseases, untuk menerjemahkan nama tampilan Top-3. */
  export let diseases = [];

  const dispatch = createEventDispatcher();

  $: displayNameOf = (className) =>
    diseases.find((item) => item.class_name === className)?.display_name || fallbackLabel(className);

  $: status = resultStatus(result);
  $: isUnknown = status === 'unknown';
  $: named = hasClassInfo(result);
  $: showTreatment = canShowTreatment(result);
  $: needsVerification = status === 'review_required';

  // Top-3 hanya dibangun kalau backend benar-benar mengirim probabilities.
  $: top = topPredictions(result?.probabilities, displayNameOf, 3);

  $: mainLabel = result?.display_name || fallbackLabel(result?.prediction);
  $: confidence = Number(result?.confidence) || 0;
  $: healthy = isHealthyClass(result?.prediction);
  $: hasDetailSections =
    named && (result?.description || result?.symptoms || result?.recommendation || result?.treatment);
</script>

{#if result}
  <div class="stack lg">
    <section class="card">
      <div class="card-head">
        <div>
          <p class="eyebrow">Hasil Analisis AI</p>
          <h2 class="result-name">
            {#if isUnknown}
              Hasil belum dapat dipastikan
            {:else if named}
              {mainLabel}
            {:else}
              Kondisi daun belum dapat ditentukan
            {/if}
          </h2>
          {#if named}
            <p class="result-class-code">{result.prediction}</p>
          {/if}
        </div>
        <ResultStatusBadge {status} />
      </div>

      {#if isUnknown}
        <p class="muted" style="margin-bottom: 14px">
          Karakteristik pada gambar belum cukup sesuai dengan kelas yang dikenali sistem. Silakan
          mengambil foto ulang atau berkonsultasi dengan penyuluh pertanian.
        </p>
      {:else if named}
        <p class="muted small" style="margin-bottom: 4px">Kemungkinan utama</p>
      {:else}
        <p class="muted" style="margin-bottom: 14px">
          {result.message ||
            'Tingkat keyakinan model pada foto ini belum mencukupi untuk menyebut satu kondisi daun.'}
        </p>
      {/if}

      {#if confidence > 0}
        <div class="confidence-block">
          <div class="confidence-label">
            <span>Tingkat keyakinan model</span>
            <span class="confidence-value">{formatPercent(confidence, 2)}</span>
          </div>
          <div class={`meter ${meterTone(result)}`}>
            <span style={`width: ${Math.max(0, Math.min(100, confidence * 100))}%`}></span>
          </div>
          <p class="tiny muted">
            Angka ini adalah tingkat keyakinan model pada satu foto, bukan akurasi model secara keseluruhan.
          </p>
        </div>
      {/if}

      {#if needsVerification}
        <div style="margin-top: 14px">
          <Alert tone="warn" title="Perlu verifikasi">
            {LOW_CONFIDENCE_WARNING}
          </Alert>
        </div>
      {/if}

      {#if result.recommendation && !named}
        <p class="small" style="margin-top: 12px">{result.recommendation}</p>
      {/if}

      {#if isUnknown || !named}
        <div class="button-row two" style="margin-top: 16px">
          <button class="button" type="button" on:click={() => dispatch('retake')}>
            <Camera size={18} /> Ambil Foto Ulang
          </button>
          <a class="button secondary" href="/guide">
            <BookOpen size={18} /> Lihat Panduan Foto
          </a>
        </div>
      {/if}
    </section>

    {#if previewUrl || result.visualization_image_url}
      <section class="card">
        <div class="card-head">
          <h2>Foto yang dianalisis</h2>
        </div>
        <HeatmapOverlay
          imageUrl={previewUrl}
          heatmapUrl={result.visualization_image_url}
          showHeatmap={!!result.visualization_image_url}
        />
        {#if result.visualization_note}
          <p class="muted tiny" style="margin-top: 8px">{result.visualization_note}</p>
        {/if}
      </section>
    {/if}

    {#if !isUnknown && top.length > 0}
      <TopPredictions items={top} title="Tiga kemungkinan teratas" />
    {/if}

    {#if hasDetailSections}
      <section>
        <h2 class="section-title"><FileText size={18} /> Detail hasil</h2>

        {#if result.description}
          <Accordion title="Deskripsi" icon={Leaf} open>
            <p>{result.description}</p>
            {#if result.scientific_name && result.scientific_name !== '-'}
              <p class="muted small" style="margin-top: 8px">
                Penyebab: <em>{result.scientific_name}</em>
                {#if result.super_category} · {result.super_category}{/if}
              </p>
            {/if}
          </Accordion>
        {/if}

        {#if result.symptoms}
          <Accordion title={healthy ? 'Karakteristik Daun Sehat' : 'Gejala Umum'} icon={Stethoscope}>
            <p>{result.symptoms}</p>
          </Accordion>
        {/if}

        {#if result.recommendation}
          <Accordion title="Pencegahan" icon={Lightbulb}>
            <p>{result.recommendation}</p>
          </Accordion>
        {/if}

        {#if showTreatment && result.treatment}
          <Accordion title={healthy ? 'Perawatan Lanjutan' : 'Penanganan Awal'} icon={Wrench}>
            <p>{result.treatment}</p>
          </Accordion>
        {/if}

        {#if showTreatment}
          <Accordion title="Bahan Pengendali / Rekomendasi" icon={Pill}>
            <MedicineList medicines={result.medicines ?? []} />
          </Accordion>
        {/if}
      </section>
    {/if}

    <div class="button-row two">
      <button class="button" type="button" on:click={() => dispatch('retake')}>
        <RotateCcw size={18} /> Analisis Foto Lain
      </button>
      <!-- Backend sudah menyimpan setiap hasil ke prediction_history secara
           otomatis, jadi tombol ini hanya membuka riwayat dan tidak pernah
           mengirim permintaan simpan baru. -->
      <a class="button secondary" href="/history">Lihat Riwayat</a>
      {#if named}
        <a class="button ghost" href={`/diseases/${encodeURIComponent(result.prediction)}`}>
          Lihat Informasi Penyakit
        </a>
      {:else}
        <a class="button ghost" href="/diseases">Lihat Informasi Penyakit</a>
      {/if}
    </div>

    <p class="muted tiny">Hasil identifikasi otomatis tersimpan pada Riwayat Identifikasi.</p>

    <p class="disclaimer">
      Hasil ini merupakan identifikasi awal berbasis Artificial Intelligence dan tidak menggantikan
      pemeriksaan penyuluh pertanian atau tenaga ahli.
    </p>
  </div>
{/if}
