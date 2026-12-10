# Konfirmasi Handoff FE–BE: Collaboration Flow

Tanggal: 19 November 2026  
Status: BE sudah disesuaikan dengan kontrak FE

## Status

| Status | Keterangan |
|---|---|
| `PENDING` | Menunggu keputusan pemilik diskusi |
| `ACCEPTED` | Disetujui dan applicant menjadi anggota kolaborasi |
| `REJECTED` | Ditolak oleh pemilik diskusi |
| `WITHDRAWN` | Dibatalkan oleh applicant |

Status dikirim dalam uppercase.

## 1. Mengajukan Kolaborasi

```http
POST /api/v1/discussions/{discussionId}/collaboration-requests
Authorization: Bearer <access_token>
Content-Type: application/json
```

Payload utama:

```json
{
  "discussion_id": "discussion-uuid",
  "proposed_contribution": "Kontribusi yang ditawarkan calon kolaborator"
}
```

Alias camelCase tetap diterima:

```json
{
  "discussionId": "discussion-uuid",
  "proposedContribution": "Kontribusi yang ditawarkan calon kolaborator"
}
```

Untuk endpoint berbasis path, `discussion_id` dari path menjadi sumber kebenaran.

Aturan BE:

- Applicant diambil dari JWT.
- Applicant tidak boleh mengajukan pada diskusinya sendiri.
- Diskusi `private` tidak menerima pengajuan umum.
- Dua request `PENDING` untuk diskusi yang sama ditolak dengan `409`.
- Request `REJECTED` dapat diajukan kembali.

Response berhasil: `201 Created`

```json
{
  "data": {
    "id": "request-uuid",
    "discussion_id": "discussion-uuid",
    "applicant_id": "applicant-uuid",
    "proposed_contribution": "Kontribusi yang ditawarkan calon kolaborator",
    "status": "PENDING",
    "created_at": "2026-11-19T10:00:00Z",
    "applicant": {
      "id": "applicant-uuid",
      "fullName": "Nama Pengaju",
      "role": "Profesional",
      "affiliation": "Nama Instansi",
      "avatarUrl": "https://..."
    }
  },
  "message": "Collaboration request submitted successfully"
}
```

## 2. Notifikasi Pemilik Diskusi

```http
GET /api/v1/notifications
Authorization: Bearer <access_token>
```

Notifikasi pengajuan membawa identifier untuk membuka diskusi dan request:

```json
{
  "type": "collaboration",
  "title": "New Collaboration Request",
  "message": "Nama Pengaju has submitted a collaboration request on 'Judul Diskusi'",
  "actor": {
    "id": "applicant-uuid",
    "fullName": "Nama Pengaju",
    "role": "Profesional",
    "affiliation": "Nama Instansi",
    "avatarUrl": "https://..."
  },
  "discussionId": "discussion-uuid",
  "requestId": "request-uuid",
  "status": "PENDING",
  "isRead": false,
  "createdAt": "2026-11-19T10:00:00Z"
}
```

## 3. Mengambil Daftar Request

```http
GET /api/v1/collaborations/requests
Authorization: Bearer <access_token>
```

BE hanya mengembalikan request yang relevan:

- Request yang dibuat oleh user login.
- Request untuk diskusi/project milik user login.

Gunakan `request.id`, `applicant_id`, dan `status` untuk menentukan action FE.

## 4. Approve Request

```http
PATCH /api/v1/collaborations/requests/{requestId}/approve
Authorization: Bearer <access_token>
```

Payload opsional:

```json
{
  "title": "Judul kolaborasi",
  "background": "Latar belakang kolaborasi",
  "objective": "Tujuan kolaborasi",
  "expected_output": "Output kolaborasi",
  "visibility": "public"
}
```

Response:

```json
{
  "data": {
    "request_id": "request-uuid",
    "status": "ACCEPTED",
    "projectId": "project-uuid",
    "groupChatId": "group-chat-uuid",
    "collaboration": {
      "id": "project-uuid",
      "discussion_id": "discussion-uuid",
      "initiator_id": "owner-uuid",
      "members": ["owner-uuid", "applicant-uuid"],
      "status": "ACTIVE",
      "visibility": "public",
      "group_chat_id": "group-chat-uuid"
    }
  },
  "message": "Collaboration request approved successfully"
}
```

Approve hanya dapat dilakukan oleh pemilik diskusi/project. Setelah approve, BE menambahkan applicant sebagai anggota project dan group chat serta mengirim notifikasi.

## 5. Reject Request

```http
PATCH /api/v1/collaborations/requests/{requestId}/reject
Authorization: Bearer <access_token>
```

Payload opsional:

```json
{
  "reason": "Kebutuhan kolaborasi sudah terpenuhi"
}
```

Response:

```json
{
  "data": {
    "request_id": "request-uuid",
    "status": "REJECTED"
  },
  "message": "Collaboration request rejected successfully"
}
```

Alasan reject disimpan pada `rejection_reason`.

## 6. Withdraw Request

```http
DELETE /api/v1/collaborations/requests/{requestId}
Authorization: Bearer <access_token>
```

Endpoint ini hanya dapat digunakan oleh applicant. Status berubah menjadi `WITHDRAWN`.

## Hak Akses

| Aksi | Pemilik | Applicant | User lain |
|---|---:|---:|---:|
| Melihat diskusi public | Ya | Ya | Ya |
| Mengajukan kolaborasi | Tidak untuk diskusi sendiri | Ya | Ya |
| Melihat request diskusi | Ya | Hanya request miliknya | Tidak |
| Approve/reject | Ya | Tidak | Tidak |
| Withdraw | Tidak | Ya, request miliknya | Tidak |

Jika bukan pemilik diskusi/project, approve/reject mengembalikan `403 Forbidden`.

## Catatan FE

- Gunakan `request.id` sebagai `{requestId}`.
- Tampilkan approve/reject hanya untuk request `PENDING` yang ditujukan ke diskusi milik user login.
- Setelah approve/reject/withdraw, refresh daftar request dan notifikasi.
- Jangan memakai `POST /api/v1/discussions/{id}/collaboration` untuk flow approval. Endpoint tersebut hanya menandai diskusi sebagai kolaborasi.
- Field snake_case adalah kontrak utama BE; alias camelCase tetap diterima/dikirim untuk kompatibilitas.
