<script>
  import { onMount } from "svelte";
  import { ImagePlus, Pencil, Pill, Save, Trash2, X } from "lucide-svelte";
  import Alert from "../../../components/Alert.svelte";
  import {
    assetUrl,
    deleteDiseasePhoto,
    getDiseases,
    getMedicines,
    setDiseaseMedicines,
    updateDisease,
    uploadDiseasePhoto,
  } from "$lib/api";
  import { MODEL_CLASSES } from "$lib/classes";
  import { adminRequest } from "$lib/stores/admin";

  let diseases = [];
  let medicines = [];
  let loading = true;
  let error = "";
  let notice = "";

  let editing = null;
  let links = [];
  let saving = false;
  let photoInput;

  async function load() {
    const result = await adminRequest(() =>
      Promise.all([getDiseases(), getMedicines()]),
    );
    loading = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }
    [diseases, medicines] = result.data.map((value) => value ?? []);
  }

  // Urutan mengikuti index kelas model, bukan urutan abjad dari database.
  $: ordered = MODEL_CLASSES.map((klass) =>
    diseases.find((item) => item.class_name === klass.name),
  ).filter(Boolean);

  function openEditor(item) {
    editing = { ...item };
    links = (item.medicines || []).map((m) => ({
      medicine_id: m.id,
      usage_note: m.usage_note || "",
    }));
    error = "";
  }

  function isLinked(id) {
    return links.some((link) => link.medicine_id === id);
  }

  function toggleLink(id) {
    links = isLinked(id)
      ? links.filter((link) => link.medicine_id !== id)
      : [...links, { medicine_id: id, usage_note: "" }];
  }

  function setNote(id, note) {
    links = links.map((link) =>
      link.medicine_id === id ? { ...link, usage_note: note } : link,
    );
  }

  function flash(message) {
    notice = message;
    setTimeout(() => (notice = ""), 3500);
  }

  async function save() {
    if (!editing.display_name?.trim()) {
      error = "Nama tampilan wajib diisi.";
      return;
    }

    saving = true;
    const result = await adminRequest(async () => {
      await updateDisease(editing.id, editing);
      await setDiseaseMedicines(editing.id, links);
      return getDiseases();
    });
    saving = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }

    diseases = result.data ?? diseases;
    editing = null;
    error = "";
    flash("Informasi penyakit tersimpan.");
  }

  async function handlePhoto(event) {
    const file = event.currentTarget.files?.[0];
    if (!file || !editing?.id) return;

    const result = await adminRequest(() =>
      uploadDiseasePhoto(editing.id, file),
    );
    if (photoInput) photoInput.value = "";
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }

    editing = { ...editing, image_path: result.data.image_path };
    diseases = diseases.map((item) =>
      item.id === editing.id ? editing : item,
    );
    flash("Foto acuan diperbarui.");
  }

  async function removePhoto() {
    if (!editing?.id || !confirm("Hapus foto acuan penyakit ini?")) return;

    const result = await adminRequest(() => deleteDiseasePhoto(editing.id));
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }

    editing = { ...editing, image_path: "" };
    diseases = diseases.map((item) =>
      item.id === editing.id ? editing : item,
    );
    flash("Foto acuan dihapus.");
  }

  onMount(load);
</script>

<div class="stack lg">
  <header class="page-header">
    <h1>Kelola Informasi Penyakit</h1>
    <p class="page-subtitle">
      Ubah nama tampilan dan konten tiap kelas. Nama kelas model dan urutannya
      tidak dapat diubah.
    </p>
  </header>

  {#if notice}<Alert tone="success">{notice}</Alert>{/if}
  {#if error}<Alert tone="error">{error}</Alert>{/if}

  {#if loading}
    <p class="muted">Memuat data...</p>
  {:else if editing}
    <section class="card">
      <div class="card-head">
        <div>
          <p class="eyebrow">Kelas {editing.class_name}</p>
          <h2>Edit informasi</h2>
        </div>
        <button
          class="icon-button"
          type="button"
          aria-label="Tutup"
          on:click={() => (editing = null)}
        >
          <X size={18} />
        </button>
      </div>

      <div class="stack">
        <div class="form-grid two">
          <label class="field">
            <span>Nama tampilan</span>
            <input bind:value={editing.display_name} />
          </label>
          <label class="field">
            <span>Nama ilmiah / penyebab</span>
            <input bind:value={editing.scientific_name} />
          </label>
        </div>

        <label class="field">
          <span>Kategori / cara penyebaran</span>
          <input
            bind:value={editing.super_category}
            placeholder="Jamur udara / Virus / Bakteri"
          />
        </label>

        <label class="field">
          <span>Deskripsi</span>
          <textarea rows="3" bind:value={editing.description}></textarea>
        </label>

        <label class="field">
          <span>Gejala umum</span>
          <textarea rows="3" bind:value={editing.symptoms}></textarea>
        </label>

        <label class="field">
          <span>Pencegahan</span>
          <textarea rows="3" bind:value={editing.recommendation}></textarea>
        </label>

        <label class="field">
          <span>Penanganan awal</span>
          <textarea rows="3" bind:value={editing.treatment}></textarea>
        </label>

        <div class="field">
          <span>Foto acuan penyakit</span>
          {#if editing.image_path}
            <img
              class="admin-photo-preview"
              src={assetUrl(editing.image_path)}
              alt={`Foto acuan ${editing.display_name}`}
            />
          {:else}
            <p class="muted small">Belum ada foto acuan.</p>
          {/if}
          <div class="button-row">
            <label class="button secondary" for="disease-photo">
              <ImagePlus size={16} />
              {editing.image_path ? "Ganti foto" : "Unggah foto"}
            </label>
            <input
              id="disease-photo"
              class="sr-only"
              bind:this={photoInput}
              type="file"
              accept="image/jpeg,image/png,image/webp"
              on:change={handlePhoto}
            />
            {#if editing.image_path}
              <button class="button ghost" type="button" on:click={removePhoto}
                ><Trash2 size={16} /> Hapus foto</button
              >
            {/if}
          </div>
        </div>
      </div>

      <h3 class="section-title" style="margin-top: 22px">
        <Pill size={17} /> Bahan pengendali untuk kelas ini
      </h3>

      {#if medicines.length === 0}
        <p class="muted small">
          Belum ada data obat. Tambahkan lebih dulu di halaman Kelola Obat.
        </p>
      {:else}
        <div class="stack sm">
          {#each medicines as item (item.id)}
            <div>
              <label class="checkbox-row" class:checked={isLinked(item.id)}>
                <input
                  type="checkbox"
                  checked={isLinked(item.id)}
                  on:change={() => toggleLink(item.id)}
                />
                <span>{item.name}</span>
              </label>
              {#if isLinked(item.id)}
                <input
                  class="input"
                  style="margin-top: 6px"
                  placeholder="Catatan pemakaian (opsional)"
                  value={links.find((link) => link.medicine_id === item.id)
                    ?.usage_note || ""}
                  on:input={(event) =>
                    setNote(item.id, event.currentTarget.value)}
                />
              {/if}
            </div>
          {/each}
        </div>
      {/if}

      <div class="form-actions">
        <button class="button" type="button" on:click={save} disabled={saving}>
          <Save size={16} />
          {saving ? "Menyimpan..." : "Simpan"}
        </button>
        <button
          class="button ghost"
          type="button"
          on:click={() => (editing = null)}>Batal</button
        >
      </div>
    </section>
  {:else}
    <div class="admin-list">
      {#each ordered as item (item.class_name)}
        <button
          class="admin-row"
          type="button"
          on:click={() => openEditor(item)}
        >
          <div class="admin-row-body">
            <p class="admin-row-title">{item.display_name}</p>
            <p class="admin-row-meta">
              {item.class_name} · {item.super_category || "Tanpa kategori"} ·
              {(item.medicines || []).length} bahan pengendali
            </p>
          </div>
          <Pencil size={16} />
        </button>
      {/each}
    </div>
  {/if}
</div>
