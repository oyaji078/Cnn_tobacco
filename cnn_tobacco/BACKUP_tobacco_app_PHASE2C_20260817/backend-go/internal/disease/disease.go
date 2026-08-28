package disease

// Classes harus sama persis (nama dan urutan) dengan model.classes di
// training-python/configs/train_config.yaml, karena urutannya menentukan
// index output softmax model ONNX.
//
// Taksonomi final 6 kelas (5 penyakit + 1 daun sehat), subset Dataset_citra1:
//
//	0 = brown_spot   (Alternaria alternata        - jamur udara)
//	1 = cmv          (Cucumber mosaic virus       - virus)
//	2 = frog_eye     (Cercospora nicotianae       - jamur udara)
//	3 = healthy      (daun sehat)
//	4 = tmv          (Tobacco mosaic virus        - virus)
//	5 = wildfire     (Pseudomonas syringae tabaci - bakteri)
//
// Index di sini juga menentukan id baris disease_classes di database:
// id = index + 1 (lihat migrations/003_six_class_model.sql).
var Classes = []string{
	"brown_spot",
	"cmv",
	"frog_eye",
	"healthy",
	"tmv",
	"wildfire",
}

func ConfidenceLevel(confidence float64) string {
	if confidence >= 0.80 {
		return "high"
	}
	if confidence >= 0.60 {
		return "medium"
	}
	return "low"
}

func DefaultRecommendation(className string) string {
	switch className {
	// Jamur udara
	// brown_spot = Alternaria alternata (dulu kelas "alternaria_alternata").
	case "brown_spot":
		return "Pisahkan daun yang terinfeksi dan lakukan pemantauan lanjutan. Jaga jarak tanam agar daun cepat kering setelah hujan atau embun."
	// frog_eye = Cercospora nicotianae (dulu kelas "cercospora_nicotianae").
	case "frog_eye":
		return "Kurangi kelembapan berlebih dan lakukan pengendalian sesuai rekomendasi pertanian."

	// Virus
	case "cmv":
		return "Cabut tanaman sakit dan kendalikan kutu daun sebagai vektor, termasuk gulma di sekitar lahan."
	case "tmv":
		return "Cabut dan musnahkan tanaman sakit. Cuci tangan dan sterilkan alat sebelum menyentuh tanaman lain, serta larang merokok di sekitar lahan."

	// Bakteri
	case "wildfire":
		return "Penyakit bakteri yang cepat menyebar. Musnahkan daun terinfeksi, hindari kerja saat daun basah, dan sterilkan alat setelah dipakai."

	case "healthy":
		return "Daun terlihat sehat. Lanjutkan perawatan normal dan monitoring berkala."

	default:
		return "Ambil ulang foto dengan pencahayaan lebih baik dan satu daun dominan."
	}
}
