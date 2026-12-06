-- 008: edit requests (docs/02-roles-permissions.md). Anggota -> SPV -> Pengawas, or SPV -> Pengawas,
-- for changing or deleting a transaction outside the requester's own window. An approved request
-- is a one-time grant that expires (see handlers/editrequests.go). Every step is also written to
-- audit_logs, in the same transaction as the change.

CREATE TABLE edit_requests (
    id               BIGSERIAL PRIMARY KEY,
    kind             TEXT NOT NULL CHECK (kind IN ('receipt', 'output')),
    tx_id            BIGINT NOT NULL,           -- no foreign key: the transaction may be deleted by the grant
    tx_date          DATE NOT NULL,
    action           TEXT NOT NULL CHECK (action IN ('edit', 'delete')),
    reason           TEXT NOT NULL CHECK (reason <> '' AND char_length(reason) <= 255),
    status           TEXT NOT NULL CHECK (status IN ('menunggu_spv', 'menunggu_pengawas', 'disetujui', 'ditolak', 'selesai', 'kedaluwarsa')),
    requester_id     BIGINT NOT NULL REFERENCES users(id),
    requester_role   TEXT NOT NULL,
    spv_by           BIGINT REFERENCES users(id),
    spv_at           TIMESTAMPTZ,
    spv_note         TEXT NOT NULL DEFAULT '',
    pengawas_by      BIGINT REFERENCES users(id),
    pengawas_at      TIMESTAMPTZ,
    pengawas_note    TEXT NOT NULL DEFAULT '',
    approved_at      TIMESTAMPTZ,
    expires_at       TIMESTAMPTZ,
    used_at          TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX edit_requests_status_idx ON edit_requests (status);
CREATE INDEX edit_requests_requester_idx ON edit_requests (requester_id);
CREATE INDEX edit_requests_tx_idx ON edit_requests (kind, tx_id);
-- One open request per requester, transaction and action.
CREATE UNIQUE INDEX edit_requests_one_open_idx ON edit_requests (requester_id, kind, tx_id, action)
    WHERE status IN ('menunggu_spv', 'menunggu_pengawas', 'disetujui');
