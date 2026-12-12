INSERT INTO organizations (name, country_code, country, is_active) VALUES
    ('Badan Pusat Statistik', 'ID', 'Indonesia', true),
    ('Badan Riset dan Inovasi Nasional', 'ID', 'Indonesia', true),
    ('Kementerian Pendidikan Dasar dan Menengah', 'ID', 'Indonesia', true),
    ('Kementerian Pendidikan Tinggi, Sains, dan Teknologi', 'ID', 'Indonesia', true),
    ('Kementerian Ketenagakerjaan Republik Indonesia', 'ID', 'Indonesia', true),
    ('PT Astra International Tbk', 'ID', 'Indonesia', true),
    ('PT Bank Mandiri (Persero) Tbk', 'ID', 'Indonesia', true),
    ('PT Bank Rakyat Indonesia (Persero) Tbk', 'ID', 'Indonesia', true),
    ('PT PLN (Persero)', 'ID', 'Indonesia', true),
    ('PT Telkom Indonesia (Persero) Tbk', 'ID', 'Indonesia', true)
ON CONFLICT (name) DO NOTHING;

INSERT INTO industries (name, is_active) VALUES
    ('Pertanian, Kehutanan dan Perikanan', true),
    ('Pertambangan dan Penggalian', true),
    ('Industri Pengolahan', true),
    ('Pengadaan Listrik, Gas, Uap/Air Panas Dan Udara Dingin', true),
    ('Treatment Air, Limbah, Pemulihan Material Sampah & Remediasi', true),
    ('Konstruksi', true),
    ('Perdagangan Besar & Eceran; Reparasi Mobil & Sepeda Motor', true),
    ('Pengangkutan dan Pergudangan', true),
    ('Penyediaan Akomodasi Dan Penyediaan Makan Minum', true),
    ('Informasi Dan Komunikasi', true),
    ('Aktivitas Keuangan dan Asuransi', true),
    ('Real Estat', true),
    ('Aktivitas Profesional, Ilmiah Dan Teknis', true),
    ('Aktivitas Penyewaan, Ketenagakerjaan, Agen Perjalanan & Penunjang', true),
    ('Administrasi Pemerintahan, Pertahanan & Jaminan Sosial', true),
    ('Pendidikan', true),
    ('Aktivitas Kesehatan Manusia Dan Aktivitas Sosial', true),
    ('Kesenian, Hiburan Dan Rekreasi', true),
    ('Aktivitas Jasa Lainnya', true),
    ('Aktivitas Rumah Tangga Sebagai Pemberi Kerja', true),
    ('Aktivitas Badan Internasional & Badan Ekstra Internasional', true)
ON CONFLICT (name) DO NOTHING;

INSERT INTO topics (name, slug, status) VALUES
    ('Pendidikan', 'pendidikan', 'approved'),
    ('Teknologi', 'teknologi', 'approved'),
    ('Kesehatan', 'kesehatan', 'approved'),
    ('Lingkungan', 'lingkungan', 'approved'),
    ('Pertanian', 'pertanian', 'approved'),
    ('Kebijakan Publik', 'kebijakan-publik', 'approved'),
    ('Ekonomi dan Bisnis', 'ekonomi-dan-bisnis', 'approved'),
    ('Sosial dan Masyarakat', 'sosial-dan-masyarakat', 'approved')
ON CONFLICT (name) DO NOTHING;
