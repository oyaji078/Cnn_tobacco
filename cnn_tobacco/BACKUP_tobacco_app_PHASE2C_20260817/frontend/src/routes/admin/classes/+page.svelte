<script>
  import { onMount } from 'svelte';
  import { Lock, Pencil } from 'lucide-svelte';
  import Alert from '../../../components/Alert.svelte';
  import { getDiseases } from '$lib/api';
  import { CLASS_COUNT, MODEL_CLASSES } from '$lib/classes';
  import { NOT_AVAILABLE } from '$lib/format';
  import { adminRequest } from '$lib/stores/admin';

  let diseases = [];
  let error = '';
  let loading = true;

  async function load() {
    const result = await adminRequest(getDiseases);
    loading = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }
    diseases = result.data ?? [];
  }

  function rowFor(className) {
    return diseases.find((item) => item.class_name === className);
  }

  onMount(load);
</script>

<div class="stack lg">
  <header class="page-header">
    <h1>Manajemen Kelas</h1>
    <p class="page-subtitle">
      Pemetaan index output model ke nama kelas. Sistem menggunakan {CLASS_COUNT} kelas final.
    </p>
  </header>

  <Alert tone="warn" title="Mapping kelas bersifat tetap">
    Urutan dan nama kelas menentukan index output model ONNX serta id baris pada database, sehingga
    tidak dapat diubah melalui antarmuka ini dan tidak tersedia fitur penambahan kelas. Yang dapat
    diubah admin hanya nama tampilan, deskripsi, gejala, pencegahan, penanganan, dan bahan
    pengendali pada halaman Kelola Informasi Penyakit.
  </Alert>

  {#if error}
    <Alert tone="error">{error}</Alert>
  {:else if loading}
    <p class="muted">Memuat data kelas...</p>
  {:else}
    <section class="card flush">
      <div class="table-wrap">
        <table class="data-table mapping-table">
          <thead>
            <tr>
              <th>Index</th>
              <th>Nama kelas model</th>
              <th>Nama tampilan</th>
              <th>Kategori</th>
              <th>Aksi</th>
            </tr>
          </thead>
          <tbody>
            {#each MODEL_CLASSES as klass (klass.name)}
              {@const row = rowFor(klass.name)}
              <tr>
                <td data-label="Index"><Lock size={13} /> {klass.index}</td>
                <td data-label="Nama kelas model" class="result-class-code">{klass.name}</td>
                <td data-label="Nama tampilan">{row?.display_name || NOT_AVAILABLE}</td>
                <td data-label="Kategori">{row?.super_category || NOT_AVAILABLE}</td>
                <td data-label="Aksi">
                  <a class="button ghost small" href="/admin/diseases">
                    <Pencil size={14} /> Kelola konten
                  </a>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  {/if}
</div>
