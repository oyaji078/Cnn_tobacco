PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY,
    name TEXT,
    email TEXT UNIQUE,
    password_hash TEXT,
    role TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS disease_classes (
    id INTEGER PRIMARY KEY,
    class_name TEXT UNIQUE,
    display_name TEXT,
    description TEXT,
    symptoms TEXT,
    treatment TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS prediction_history (
    id INTEGER PRIMARY KEY,
    image_path TEXT,
    visualization_path TEXT,
    predicted_class TEXT,
    confidence REAL,
    confidence_level TEXT,
    model_version TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS feedback (
    id INTEGER PRIMARY KEY,
    prediction_id INTEGER,
    correct_label TEXT,
    user_note TEXT,
    is_validated_by_expert BOOLEAN DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (prediction_id) REFERENCES prediction_history(id)
);

CREATE TABLE IF NOT EXISTS model_versions (
    id INTEGER PRIMARY KEY,
    model_name TEXT,
    version TEXT,
    format TEXT,
    file_path TEXT,
    accuracy REAL,
    macro_f1 REAL,
    recall_average REAL,
    status TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS training_runs (
    id INTEGER PRIMARY KEY,
    dataset_path TEXT,
    dataset_version TEXT,
    model_name TEXT,
    backbone TEXT,
    epochs INTEGER,
    snapshot_count INTEGER,
    best_snapshot TEXT,
    accuracy REAL,
    macro_f1 REAL,
    status TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

INSERT OR IGNORE INTO disease_classes (class_name, display_name, description, symptoms, treatment)
VALUES
(
    'alternaria_alternata',
    'Alternaria Alternata',
    'Penyakit bercak daun yang dapat menimbulkan bercak coklat atau gelap pada daun tembakau.',
    'Bercak coklat, area nekrotik, perubahan warna daun.',
    'Pisahkan daun terinfeksi, jaga kelembapan, dan lakukan pemantauan lanjutan.'
),
(
    'cercospora_nicotianae',
    'Cercospora Nicotianae',
    'Penyakit bercak daun yang sering dikenal sebagai frog eye leaf spot.',
    'Bercak bulat, pusat bercak lebih terang, tepi bercak lebih gelap.',
    'Kurangi kelembapan berlebih, buang bagian terinfeksi, dan lakukan pengendalian sesuai rekomendasi pertanian.'
),
(
    'healthy',
    'Daun Sehat',
    'Daun tidak menunjukkan gejala utama penyakit yang dikenali model.',
    'Warna daun relatif normal, tidak ada bercak dominan.',
    'Lanjutkan perawatan normal dan monitoring berkala.'
);

INSERT INTO model_versions (model_name, version, format, file_path, status)
SELECT 'EfficientNetV2B0 Snapshot Ensemble', 'efficientnetv2b0-snapshot-v1', 'onnx', './models/best_model.onnx', 'pending_training'
WHERE NOT EXISTS (
    SELECT 1 FROM model_versions WHERE version = 'efficientnetv2b0-snapshot-v1'
);
