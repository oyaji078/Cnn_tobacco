-- =============================================================================
-- 002: taksonomi 16 kelas TLA, konten penyakit, data obat, dan sesi login.
--
-- Migration ini dijalankan TEPAT SEKALI (dicatat di schema_migrations), supaya
-- konten yang nanti diedit lewat halaman admin tidak tertimpa saat restart.
-- =============================================================================

-- --------------------------------------------------------------------------
-- Kolom tambahan untuk konten penyakit
-- --------------------------------------------------------------------------
ALTER TABLE disease_classes ADD COLUMN scientific_name TEXT DEFAULT '';
ALTER TABLE disease_classes ADD COLUMN super_category TEXT DEFAULT '';
ALTER TABLE disease_classes ADD COLUMN recommendation TEXT DEFAULT '';
ALTER TABLE disease_classes ADD COLUMN updated_at DATETIME;

-- --------------------------------------------------------------------------
-- Tabel obat dan relasi banyak-ke-banyak ke penyakit
-- --------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS medicines (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    active_ingredient TEXT DEFAULT '',
    category TEXT DEFAULT '',
    dosage TEXT DEFAULT '',
    description TEXT DEFAULT '',
    photo_path TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME
);

CREATE TABLE IF NOT EXISTS disease_medicines (
    disease_class_id INTEGER NOT NULL,
    medicine_id INTEGER NOT NULL,
    usage_note TEXT DEFAULT '',
    PRIMARY KEY (disease_class_id, medicine_id),
    FOREIGN KEY (disease_class_id) REFERENCES disease_classes(id) ON DELETE CASCADE,
    FOREIGN KEY (medicine_id) REFERENCES medicines(id) ON DELETE CASCADE
);

-- --------------------------------------------------------------------------
-- Sesi login admin (token opaque, bisa dicabut kapan saja)
-- --------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS sessions (
    token TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL,
    expires_at DATETIME NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);

-- --------------------------------------------------------------------------
-- Konten 16 kelas TLA
--
-- id 1..16 sengaja mengikuti urutan kelas model (disease.Classes), sehingga
-- id - 1 = index output softmax ONNX. Jangan diubah urutannya tanpa melatih
-- ulang model.
-- --------------------------------------------------------------------------
DELETE FROM disease_classes;

INSERT INTO disease_classes
    (id, class_name, display_name, scientific_name, super_category, description, symptoms, treatment, recommendation)
VALUES
(1, 'anthracnose', 'Antraknosa', 'Colletotrichum tabacum', 'Jamur udara',
 'Penyakit jamur yang menyerang persemaian dan daun bawah tembakau, terutama saat cuaca lembap dan hujan sering turun. Penyebaran utamanya lewat percikan air.',
 'Bercak kecil bulat berwarna coklat muda dengan tepi lebih gelap. Bercak dapat menyatu menjadi area nekrotik luas, dan pada serangan berat daun berlubang atau sobek.',
 'Buang dan musnahkan daun bergejala. Kurangi kerapatan tanam agar sirkulasi udara membaik. Hindari penyiraman dari atas yang memercikkan tanah ke daun.',
 'Gunakan benih sehat dan media persemaian steril. Semprot fungisida protektif saat musim hujan, dan jaga drainase persemaian tetap lancar.'),

(2, 'black_shank', 'Lanas (Black Shank)', 'Phytophthora nicotianae', 'Jamur tanah',
 'Penyakit tular tanah paling merusak pada tembakau. Patogen bertahan lama di tanah dan menyerang pangkal batang serta akar, sering mematikan tanaman secara mendadak.',
 'Pangkal batang menghitam dan busuk, empulur batang bersekat seperti tumpukan keping. Daun layu mendadak dari bawah ke atas walau tanah cukup air.',
 'Segera cabut dan musnahkan tanaman sakit beserta tanah di sekitar perakaran. Perbaiki drainase agar air tidak menggenang. Jangan menanam ulang di titik yang sama.',
 'Rotasi tanam minimal dua tahun dengan tanaman bukan inang (hindari cabai, tomat, terung). Gunakan varietas tahan dan tinggikan bedengan.'),

(3, 'brown_spot', 'Bercak Coklat', 'Alternaria alternata', 'Jamur udara',
 'Penyakit bercak daun yang umum pada daun tua menjelang panen. Serangan berat menurunkan mutu krosok karena bercak tetap terlihat setelah pengeringan.',
 'Bercak coklat bulat dengan cincin konsentris menyerupai sasaran, sering dikelilingi halo kuning. Mulai dari daun bawah lalu naik ke atas.',
 'Pisahkan daun yang terinfeksi dan lakukan pemantauan lanjutan. Jaga jarak tanam agar daun cepat kering setelah hujan atau embun.',
 'Panen daun bawah tepat waktu agar tidak menjadi sumber inokulum. Jaga keseimbangan pupuk nitrogen karena tanaman kekurangan hara lebih rentan.'),

(4, 'cmv', 'Virus Mosaik Ketimun (CMV)', 'Cucumber mosaic virus', 'Virus',
 'Virus bermosaik yang ditularkan kutu daun secara non-persisten. Inangnya sangat luas, termasuk banyak gulma di sekitar lahan.',
 'Daun belang hijau muda dan hijau tua, menyempit memanjang seperti tali sepatu, permukaan mengerut. Tanaman kerdil bila terinfeksi sejak muda.',
 'Cabut tanaman sakit dan kendalikan kutu daun sebagai vektor, termasuk gulma di sekitar lahan.',
 'Tidak ada bahan kimia yang menyembuhkan tanaman yang sudah terinfeksi. Fokuskan pada pengendalian vektor, sanitasi gulma, dan penggunaan bibit sehat.'),

(5, 'frog_eye', 'Bercak Mata Katak', 'Cercospora nicotianae', 'Jamur udara',
 'Penyakit bercak daun bertepi tegas yang khas menyerupai mata katak. Berkembang cepat pada kelembapan tinggi dan suhu hangat.',
 'Bercak bulat kecil dengan pusat berwarna putih keabuan dan tepi coklat tua yang tegas. Pada serangan berat bercak menyatu dan daun mengering.',
 'Kurangi kelembapan berlebih dan lakukan pengendalian sesuai rekomendasi pertanian. Buang daun bawah yang sudah terinfeksi berat.',
 'Atur jarak tanam agar tajuk tidak terlalu rapat. Hindari pengairan berlebihan menjelang panen dan bersihkan sisa tanaman setelah panen.'),

(6, 'genetic_abnormality', 'Kelainan Genetik', 'Non-patogen (faktor genetik)', 'Nonparasit',
 'Kelainan pertumbuhan akibat faktor genetik atau mutasi, bukan disebabkan patogen. Tidak menular ke tanaman lain.',
 'Bentuk daun tidak normal, warna belang tidak beraturan yang tidak mengikuti pola infeksi, atau pertumbuhan tanaman menyimpang sejak awal.',
 'Kelainan genetik, tidak menular. Tandai tanaman ini dan jangan dijadikan sumber benih.',
 'Tidak perlu pestisida. Cukup singkirkan tanaman menyimpang agar tidak ikut terbawa saat seleksi benih.'),

(7, 'healthy', 'Daun Sehat', '-', 'Sehat',
 'Daun tidak menunjukkan gejala penyakit yang dikenali model. Warna dan bentuk daun berada dalam kisaran normal.',
 'Warna daun hijau merata sesuai umur tanaman, permukaan mulus, tanpa bercak, klorosis, maupun nekrosis yang menonjol.',
 'Daun terlihat sehat. Lanjutkan perawatan normal dan monitoring berkala.',
 'Pertahankan pemupukan berimbang, pengairan teratur, dan pemantauan mingguan agar gejala awal penyakit cepat terdeteksi.'),

(8, 'nematodes', 'Nematoda Puru Akar', 'Meloidogyne spp.', 'Jejak hama',
 'Nematoda parasit akar yang membentuk puru atau bintil pada perakaran, sehingga penyerapan air dan hara terganggu. Gejala pada daun bersifat sekunder.',
 'Daun menguning dan layu pada siang hari meski tanah lembap, pertumbuhan kerdil dan tidak merata. Akar menunjukkan bintil atau puru saat dicabut.',
 'Periksa akar terhadap bintil, perbaiki kandungan bahan organik tanah, dan lakukan rotasi tanam dengan bukan inang.',
 'Solarisasi tanah sebelum tanam dan penambahan bahan organik sangat membantu. Gunakan bibit dari persemaian bebas nematoda.'),

(9, 'potato_tuber_moth', 'Ngengat Umbi Kentang', 'Phthorimaea operculella', 'Jejak hama',
 'Hama penggerek daun yang larvanya membuat korokan di dalam jaringan daun tembakau. Sering berpindah dari pertanaman kentang di dekatnya.',
 'Korokan atau terowongan tembus pandang di dalam helai daun, kotoran larva berwarna gelap di ujung korokan, dan daun mengering pada serangan berat.',
 'Ambil dan musnahkan larva pada daun terserang, pasang perangkap feromon, dan bersihkan sisa tanaman inang.',
 'Jangan menanam berdekatan dengan pertanaman kentang. Pantau perangkap feromon mingguan untuk menentukan waktu pengendalian yang tepat.'),

(10, 'pvy', 'Virus Y Kentang (PVY)', 'Potato virus Y', 'Virus',
 'Virus yang ditularkan kutu daun dan menimbulkan nekrosis pada tulang daun. Menurunkan bobot dan mutu krosok secara nyata.',
 'Belang mosaik disertai nekrosis coklat di sepanjang tulang daun, daun mengeriting, dan tanaman kerdil. Pada serangan berat daun gugur dini.',
 'Cabut tanaman sakit, kendalikan kutu daun, dan jauhkan pertanaman dari kebun kentang atau tomat.',
 'Tidak ada bahan kimia yang menyembuhkan tanaman terinfeksi. Utamakan bibit bebas virus, sanitasi gulma, dan pengendalian vektor sejak dini.'),

(11, 'sunscald', 'Terbakar Matahari', 'Non-patogen (cekaman panas)', 'Nonparasit',
 'Kerusakan jaringan daun akibat paparan sinar matahari dan suhu tinggi berlebih, bukan karena patogen. Sering muncul setelah hujan diikuti terik mendadak.',
 'Area pucat keputihan atau coklat kering pada bagian daun yang paling terpapar matahari, batas gejala mengikuti arah datangnya sinar.',
 'Bukan penyakit menular, akibat paparan matahari berlebih. Berikan naungan saat terik dan jaga kecukupan air.',
 'Tidak perlu pestisida. Jaga kelembapan tanah pada musim kemarau dan hindari pemangkasan berlebihan yang membuka tajuk.'),

(12, 'target_spot', 'Bercak Sasaran', 'Rhizoctonia solani (Thanatephorus cucumeris)', 'Jamur tanah',
 'Penyakit bercak yang inokulumnya berasal dari tanah dan terbawa percikan air ke daun bawah. Berkembang cepat pada tajuk yang rapat dan lembap.',
 'Bercak coklat besar dengan cincin konsentris jelas menyerupai papan sasaran, bagian tengah sering robek atau berlubang.',
 'Perbaiki drainase, hindari daun menyentuh tanah, dan singkirkan sisa tanaman yang terinfeksi dari lahan.',
 'Pasang mulsa untuk mengurangi percikan tanah ke daun. Buang daun bawah yang menyentuh tanah sebelum tajuk menutup.'),

(13, 'tmv', 'Virus Mosaik Tembakau (TMV)', 'Tobacco mosaic virus', 'Virus',
 'Virus paling menular pada tembakau. Menyebar lewat kontak mekanis, tangan, alat, dan sisa tembakau olahan termasuk rokok.',
 'Belang mosaik hijau muda dan hijau tua yang tegas antar bagian daun, permukaan daun melepuh tidak rata, pertumbuhan terhambat.',
 'Cabut dan musnahkan tanaman sakit. Cuci tangan dan sterilkan alat sebelum menyentuh tanaman lain, serta larang merokok di sekitar lahan.',
 'Tidak ada bahan kimia yang menyembuhkan. Kunci pengendaliannya adalah sanitasi ketat: cuci tangan dengan sabun, celup alat dalam larutan pemutih, dan larangan merokok di area pertanaman.'),

(14, 'tswv', 'Virus Layu Bercak Tomat (TSWV)', 'Tomato spotted wilt virus', 'Virus',
 'Virus yang ditularkan thrips secara persisten. Hanya thrips yang mengisap saat stadium larva yang mampu menularkan.',
 'Bercak cincin nekrotik coklat kemerahan pada daun, pucuk layu sepihak, dan tanaman kerdil dengan pertumbuhan tidak simetris.',
 'Cabut tanaman sakit dan kendalikan thrips sebagai vektor, serta bersihkan gulma inang di sekitar lahan.',
 'Tidak ada bahan kimia yang menyembuhkan. Pasang perangkap biru untuk memantau thrips dan kendalikan sejak persemaian.'),

(15, 'weather_fleck', 'Bercak Cuaca', 'Non-patogen (cekaman ozon)', 'Nonparasit',
 'Kerusakan daun akibat polutan ozon di udara atau fluktuasi cuaca ekstrem, bukan karena patogen. Tidak menular antar tanaman.',
 'Bintik-bintik kecil keperakan atau coklat menyebar merata di permukaan atas daun, umumnya pada daun yang sudah membuka penuh.',
 'Bukan penyakit menular, umumnya akibat polusi ozon atau cuaca ekstrem. Cukup pantau dan jaga kecukupan air serta hara.',
 'Tidak perlu pestisida. Tanaman yang cukup air dan hara lebih tahan terhadap cekaman ozon.'),

(16, 'wildfire', 'Hawar Api (Wildfire)', 'Pseudomonas syringae pv. tabaci', 'Bakteri',
 'Penyakit bakteri yang menyebar sangat cepat pada cuaca lembap dan berangin. Bakteri masuk lewat luka atau mulut daun dan dapat memusnahkan pertanaman dalam waktu singkat.',
 'Bercak nekrotik coklat dikelilingi halo kuning lebar yang khas. Bercak cepat meluas dan menyatu sehingga daun tampak seperti terbakar.',
 'Penyakit bakteri yang cepat menyebar. Musnahkan daun terinfeksi, hindari bekerja saat daun basah, dan sterilkan alat setelah dipakai.',
 'Jangan bekerja di lahan saat daun masih basah karena embun atau hujan, sebab itu mempercepat penularan. Gunakan bibit sehat dan hindari pemupukan nitrogen berlebih.');

-- --------------------------------------------------------------------------
-- Data obat awal
--
-- Catatan penting: untuk keempat penyakit virus (CMV, PVY, TMV, TSWV) tidak
-- ada bahan kimia yang menyembuhkan tanaman yang sudah terinfeksi. Obat yang
-- ditautkan ke kelas virus adalah insektisida untuk menekan VEKTOR, bukan
-- untuk mengobati virusnya.
-- --------------------------------------------------------------------------
INSERT INTO medicines (id, name, active_ingredient, category, dosage, description) VALUES
(1, 'Mankozeb 80 WP', 'Mankozeb 80%', 'Fungisida kontak',
 '2 gram per liter air, interval 7-10 hari',
 'Fungisida kontak protektif berspektrum luas. Bekerja melapisi permukaan daun sehingga harus diaplikasikan sebelum infeksi meluas.'),

(2, 'Klorotalonil 75 WP', 'Klorotalonil 75%', 'Fungisida kontak',
 '2 gram per liter air, interval 7-10 hari',
 'Fungisida kontak untuk bercak daun. Cocok digantikan bergantian dengan bahan aktif lain guna mencegah resistensi.'),

(3, 'Azoksistrobin 250 SC', 'Azoksistrobin 250 g/l', 'Fungisida sistemik',
 '0,5-1 ml per liter air, maksimal 2 kali per musim',
 'Fungisida sistemik golongan strobilurin. Diserap tanaman sehingga tetap bekerja pada daun yang baru tumbuh.'),

(4, 'Metalaksil 25 WP', 'Metalaksil 25%', 'Fungisida sistemik',
 '2 gram per liter air, disiramkan ke pangkal batang',
 'Fungisida sistemik khusus untuk Oomycota seperti Phytophthora. Diaplikasikan lewat penyiraman tanah, bukan penyemprotan daun.'),

(5, 'Fosetil-Aluminium 80 WP', 'Fosetil-Al 80%', 'Fungisida sistemik',
 '2-3 gram per liter air, siram pangkal batang',
 'Fungisida sistemik dua arah yang meningkatkan ketahanan tanaman terhadap penyakit busuk pangkal batang.'),

(6, 'Tembaga Hidroksida 77 WP', 'Tembaga hidroksida 77%', 'Bakterisida',
 '2 gram per liter air, interval 7 hari saat cuaca lembap',
 'Bakterisida berbahan tembaga untuk menekan penyakit bakteri. Hindari aplikasi saat terik untuk mencegah keracunan tembaga pada daun.'),

(7, 'Streptomisin Sulfat 20 WP', 'Streptomisin sulfat 20%', 'Bakterisida',
 '0,5-1 gram per liter air, maksimal 3 kali per musim',
 'Antibiotik pertanian untuk penyakit bakteri. Batasi penggunaannya agar tidak memicu resistensi bakteri.'),

(8, 'Imidakloprid 200 SL', 'Imidakloprid 200 g/l', 'Insektisida sistemik',
 '0,5 ml per liter air, aplikasi saat populasi kutu daun meningkat',
 'Insektisida sistemik untuk menekan kutu daun sebagai vektor virus. Tidak menyembuhkan virus, hanya memutus penularannya.'),

(9, 'Spinetoram 60 SC', 'Spinetoram 60 g/l', 'Insektisida',
 '0,5-1 ml per liter air, mulai dari persemaian',
 'Insektisida efektif terhadap thrips, vektor utama TSWV. Pengendalian harus dimulai sejak persemaian.'),

(10, 'Abamektin 18 EC', 'Abamektin 18 g/l', 'Insektisida',
 '0,5 ml per liter air, interval 7 hari',
 'Insektisida translaminar yang menembus jaringan daun sehingga efektif terhadap larva penggerek di dalam korokan.'),

(11, 'Fluopiram 400 SC', 'Fluopiram 400 g/l', 'Nematisida',
 'Sesuai anjuran label, aplikasi lewat pengairan sebelum tanam',
 'Nematisida modern untuk menekan populasi nematoda puru akar. Diaplikasikan pada tanah sebelum atau saat tanam.'),

(12, 'Trichoderma harzianum', 'Trichoderma harzianum', 'Agens hayati',
 '10-20 gram per lubang tanam, dicampur pupuk kandang matang',
 'Jamur antagonis yang menekan patogen tular tanah dan memperbaiki kesehatan perakaran. Aman untuk lingkungan dan bisa diaplikasikan berulang.'),

(13, 'Perangkap Feromon PTM', 'Feromon seks Phthorimaea operculella', 'Pengendalian non-kimia',
 '20-25 perangkap per hektar, ganti umpan tiap 4-6 minggu',
 'Perangkap feromon untuk memantau sekaligus menekan populasi ngengat jantan. Berguna menentukan waktu pengendalian yang tepat.');

-- --------------------------------------------------------------------------
-- Relasi obat ke penyakit
-- --------------------------------------------------------------------------
INSERT INTO disease_medicines (disease_class_id, medicine_id, usage_note) VALUES
-- anthracnose
(1, 1, 'Semprot preventif saat musim hujan, terutama di persemaian.'),
(1, 3, 'Gunakan bergantian dengan fungisida kontak untuk mencegah resistensi.'),
-- black_shank
(2, 4, 'Siramkan ke pangkal batang, bukan disemprot ke daun.'),
(2, 5, 'Aplikasi preventif pada lahan dengan riwayat lanas.'),
(2, 12, 'Campurkan ke lubang tanam bersama pupuk kandang matang.'),
-- brown_spot
(3, 1, 'Aplikasi dimulai dari daun bawah yang paling dulu terserang.'),
(3, 2, 'Rotasikan dengan Mankozeb agar patogen tidak cepat resisten.'),
-- cmv (vektor kutu daun)
(4, 8, 'Menekan kutu daun sebagai vektor. Tidak menyembuhkan tanaman yang sudah terinfeksi.'),
-- frog_eye
(5, 2, 'Semprot merata termasuk permukaan bawah daun.'),
(5, 3, 'Maksimal dua kali per musim untuk mencegah resistensi strobilurin.'),
-- nematodes
(8, 11, 'Aplikasi lewat pengairan sebelum atau saat tanam.'),
(8, 12, 'Perbaiki kesehatan perakaran sekaligus menekan nematoda secara hayati.'),
-- potato_tuber_moth
(9, 10, 'Efektif menembus korokan tempat larva bersembunyi.'),
(9, 13, 'Pasang sejak awal tanam untuk memantau populasi ngengat.'),
-- pvy (vektor kutu daun)
(10, 8, 'Menekan kutu daun sebagai vektor. Tidak menyembuhkan virusnya.'),
-- target_spot
(12, 1, 'Fokuskan pada daun bawah yang dekat permukaan tanah.'),
(12, 2, 'Aplikasi setelah hujan deras saat percikan tanah meningkat.'),
(12, 12, 'Menekan inokulum Rhizoctonia yang bertahan di tanah.'),
-- tswv (vektor thrips)
(14, 9, 'Kendalikan thrips sejak persemaian. Tidak menyembuhkan virusnya.'),
-- wildfire
(16, 6, 'Aplikasi saat cuaca lembap, hindari penyemprotan di bawah terik matahari.'),
(16, 7, 'Batasi maksimal tiga kali per musim untuk mencegah resistensi bakteri.');
