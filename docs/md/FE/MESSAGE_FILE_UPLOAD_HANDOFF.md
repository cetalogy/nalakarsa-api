# Handoff FE — Upload File pada Pesan

Dokumen ini menjelaskan alur upload lampiran untuk pesan direct chat dan group chat.

## Alur yang wajib digunakan

Upload file dan kirim pesan adalah dua request terpisah:

1. FE upload file ke endpoint attachment.
2. BE mengembalikan `path`, `url`, dan metadata file.
3. FE mengirim pesan JSON dengan `attachment_path` dan metadata dari response upload.
4. Pesan yang tersimpan dan endpoint daftar pesan akan mengembalikan object `attachment`.

`url` hasil upload adalah signed URL dan berlaku sementara. Untuk penyimpanan pesan, gunakan nilai `path` sebagai `attachment_path`, bukan `url`.

## Authentication

Semua endpoint di bawah membutuhkan JWT:

```http
Authorization: Bearer <access_token>
```

## 1. Direct chat

Endpoint utama:

```http
POST /api/v1/conversations/{conversationId}/attachments
Content-Type: multipart/form-data
```

Alias yang juga tersedia:

```http
POST /api/v1/chat/contacts/{conversationId}/attachments
```

Field multipart yang wajib dikirim:

| Field | Tipe | Wajib | Keterangan |
|---|---|---:|---|
| `file` | File | Ya | File yang akan dikirim sebagai lampiran |

Contoh FE:

```js
const formData = new FormData()
formData.append('file', selectedFile)

const uploadResponse = await api.post(
  `/api/v1/conversations/${conversationId}/attachments`,
  formData,
  { headers: { Authorization: `Bearer ${accessToken}` } }
)

const attachment = uploadResponse.data.data
```

Response `201 Created`:

```json
{
  "data": {
    "path": "conversations/{conversationId}/pending/{generated-id}.png",
    "url": "https://.../storage/v1/object/sign/Chat-attachments/...token...",
    "name": "gambar.png",
    "mime_type": "image/png",
    "size": 24576,
    "type": "image"
  },
  "message": "Attachment uploaded successfully",
  "timestamp": "2026-11-19T00:00:00Z",
  "request_id": "..."
}
```

Kirim pesan setelah upload:

```http
POST /api/v1/conversations/{conversationId}/messages
Content-Type: application/json
```

```json
{
  "client_message_id": "fe-generated-unique-id",
  "text": "Berikut file yang saya kirim",
  "attachment_path": "conversations/{conversationId}/pending/{generated-id}.png",
  "attachment_name": "gambar.png",
  "attachment_mime_type": "image/png",
  "attachment_size": 24576,
  "attachment_type": "image"
}
```

`text` boleh kosong jika pesan hanya berisi file, tetapi `attachment_path` harus tetap diisi.

## 2. Group chat

Endpoint upload:

```http
POST /api/v1/chats/groups/{groupId}/attachments
Content-Type: multipart/form-data
```

Field multipart sama seperti direct chat: `file`.

Contoh pengiriman pesan group:

```http
POST /api/v1/chats/groups/{groupId}/messages
Content-Type: application/json
```

```json
{
  "client_message_id": "fe-generated-unique-id",
  "content": "File untuk dibahas bersama",
  "attachment_path": "conversations/{groupId}/pending/{generated-id}.pdf",
  "attachment_name": "dokumen.pdf",
  "attachment_mime_type": "application/pdf",
  "attachment_size": 102400,
  "attachment_type": "file"
}
```

## Format attachment pada response pesan

Pesan dengan lampiran memiliki field berikut:

```json
{
  "attachment": {
    "path": "conversations/{id}/pending/{generated-id}.png",
    "url": "https://...signed-url...",
    "name": "gambar.png",
    "mime_type": "image/png",
    "size": 24576,
    "type": "image"
  }
}
```

Gunakan `attachment.url` untuk menampilkan atau mengunduh file. Jangan membentuk URL Supabase sendiri dari `path`.

## File yang didukung

| MIME type | Kategori response |
|---|---|
| `image/jpeg` | `image` |
| `image/jpg` | `image` |
| `image/png` | `image` |
| `application/pdf` | `file` |
| `application/msword` | `file` |
| `application/vnd.openxmlformats-officedocument.wordprocessingml.document` | `file` |

Batas ukuran default adalah **10 MB** (`SUPABASE_CHAT_MAX_FILE_SIZE=10485760`).

## Error yang perlu ditangani FE

| HTTP | Contoh message | Penanganan |
|---:|---|---|
| `400` | `File is required` | Pastikan field multipart bernama `file` |
| `400` | `unsupported file type` | Tolak tipe file sebelum upload atau tampilkan pesan validasi |
| `400` | `file size exceeds the maximum limit` | Batasi ukuran file maksimal 10 MB |
| `400` | `not a member of this conversation` | Refresh akses atau conversation yang dipilih |
| `403` | `unauthorized to upload attachment to this group chat` | Pastikan user merupakan anggota group |
| `401` | token tidak valid/kedaluwarsa | Refresh token lalu ulangi request |

## Catatan implementasi FE

- Jangan menetapkan `Content-Type: multipart/form-data` secara manual jika menggunakan Axios/browser; biarkan browser mengisi boundary multipart.
- Jangan mengirim `FormData` ke endpoint `/messages`; endpoint pesan menerima JSON.
- Jangan menyimpan signed `url` sebagai `attachment_path`.
- Jika upload berhasil tetapi pengiriman pesan dibatalkan, file berada di folder `pending` dan belum menjadi pesan.
- Setelah message response diterima, gunakan `data.attachment.url` atau `data.attachment.path` sesuai kebutuhan tampilan.

