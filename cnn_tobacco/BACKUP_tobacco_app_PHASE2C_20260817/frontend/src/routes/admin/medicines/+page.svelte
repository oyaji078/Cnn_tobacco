<script>
  import { onMount } from 'svelte';
  import { ImagePlus, Pencil, Pill, Plus, Save, Trash2, X } from 'lucide-svelte';
  import Alert from '../../../components/Alert.svelte';
  import StateBlock from '../../../components/StateBlock.svelte';
  import {
    assetUrl, createMedicine, deleteMedicine, getMedicines, updateMedicine, uploadMedicinePhoto
  } from '$lib/api';
  import { adminRequest } from '$lib/stores/admin';

  let medicines = [];
  let loading = true;
  let error = '';
  let notice = '';

  let editing = null;
  let saving = false;
  let photoInput;

  async function load() {
    const result = await adminRequest(getMedicines);
    loading = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }
    medicines = result.data ?? [];
  }

  async function refresh() {
    const result = await adminRequest(getMedicines);
    if (result.data) medicines = result.data ?? [];
  }

  function flash(message) {
    notice = message;
    setTimeout(() => (notice = ''), 3500);
  }

  function newMedicine() {
    editing = {
      id: 0,
      name: '',
      active_ingredient: '',
      category: '',
      dosage: '',
      description: '',
      photo_path: ''
    };
    error = '';
  }

  async function save() {
    if (!editing.name?.trim()) {
      error = 'Nama bahan pengendali wajib diisi.';
      return;
    }

    saving = true;
    const result = await adminRequest(async () => {
      if (editing.id) {
        await updateMedicine(editing.id, editing);
        return editing.id;
      }
      const created = await createMedicine(editing);
      return created.id;
    });
    saving = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }

    await refresh();
    editing = medicines.find((item) => item.id === result.data) || null;
    error = '';
    flash('Data bahan pengendali tersimpan.');
  }

  async function remove(item) {
    if (!confirm(`Hapus "${item.name}"? Tautannya ke semua kelas ikut terhapus.`)) return;

    const result = await adminRequest(() => deleteMedicine(item.id));
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }

    await refresh();
    if (editing?.id === item.id) editing = null;
    flash('Data dihapus.');
  }

  async function handlePhoto(event) {
    const file = event.currentTarget.files?.[0];
    if (!file || !editing?.id) return;

    const result = await adminRequest(() => uploadMedicinePhoto(editing.id, file));
    if (photoInput) photoInput.value = '';
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }

    editing = { ...editing, photo_path: result.data.photo_path };
    await refresh();
    flash('Foto diperbarui.');
  }

  onMount(load);
</script>

<div class="stack lg">
  <header class="page-header">
    <h1>Kelola Obat &amp; Penanganan</h1>
    <p class="page-subtitle">
      Data bahan pengendali yang dapat ditautkan ke tiap kelas pada halaman Kelola Informasi Penyakit.
    </p>
  </header>

  {#if notice}<Alert tone="success">{notice}</Alert>{/if}
  {#if error}<Alert tone="error">{error}</Alert>{/if}

  {#if loading}
    <p class="muted">Memuat data...</p>
  {:else if editing}
    <section class="card">
      <div class="card-head">
        <h2>{editing.id ? 'Edit bahan pengendali' : 'Bahan pengendali baru'}</h2>
        <button class="icon-button" type="button" aria-label="Tutup" on:click={() => (editing = null)}>
          <X size={18} />
        </button>
      </div>

      <div class="stack">
        <div class="form-grid two">
          <label class="field">
            <span>Nama</span>
            <input bind:value={editing.name} />
          </label>
          <label class="field">
            <span>Bahan aktif</span>
            <input bind:value={editing.active_ingredient} />
          </label>
          <label class="field">
            <span>Kategori</span>
            <input bind:value={editing.category} placeholder="Fungisida / Insektisida / Bakterisida" />
          </label>
          <label class="field">
            <span>Dosis</span>
            <input bind:value={editing.dosage} placeholder="2 gram per liter air" />
          </label>
        </div>

        <label class="field">
          <span>Deskripsi</span>
          <textarea rows="3" bind:value={editing.description}></textarea>
        </label>
      </div>

      <h3 class="section-title" style="margin-top: 22px"><ImagePlus size={17} /> Foto</h3>
      {#if editing.id}
        <div class="photo-editor">
          {#if editing.photo_path}
            <img class="photo-preview" src={assetUrl(editing.photo_path)} alt={editing.name} />
          {:else}
            <span class="photo-preview placeholder"><Pill size={26} /></span>
          {/if}
          <input
            type="file"
            accept="image/jpeg,image/png,image/webp"
            bind:this={photoInput}
            on:change={handlePhoto}
          />
        </div>
      {:else}
        <p class="muted small">Simpan data terlebih dahulu, lalu foto dapat diunggah.</p>
      {/if}

      <div class="form-actions">
        <button class="button" type="button" on:click={save} disabled={saving}>
          <Save size={16} /> {saving ? 'Menyimpan...' : 'Simpan'}
        </button>
        {#if editing.id}
          <button class="button danger" type="button" on:click={() => remove(editing)}>
            <Trash2 size={16} /> Hapus
          </button>
        {/if}
        <button class="button ghost" type="button" on:click={() => (editing = null)}>Batal</button>
      </div>
    </section>
  {:else}
    <div class="row between">
      <p class="muted small">{medicines.length} bahan pengendali terdaftar.</p>
      <button class="button small" type="button" on:click={newMedicine}>
        <Plus size={15} /> Tambah
      </button>
    </div>

    {#if medicines.length === 0}
      <StateBlock icon={Pill} title="Belum ada data bahan pengendali." />
    {:else}
      <div class="admin-list">
        {#each medicines as item (item.id)}
          <button class="admin-row" type="button" on:click={() => (editing = { ...item })}>
            {#if item.photo_path}
              <img class="row-thumb" src={assetUrl(item.photo_path)} alt={item.name} loading="lazy" />
            {:else}
              <span class="row-thumb placeholder"><Pill size={17} /></span>
            {/if}
            <div class="admin-row-body">
              <p class="admin-row-title">{item.name}</p>
              <p class="admin-row-meta">{item.category || 'Tanpa kategori'}</p>
            </div>
            <Pencil size={16} />
          </button>
        {/each}
      </div>
    {/if}
  {/if}
</div>
