// All user-facing labels in one place (Indonesian), so wording is easy to review and change.
export const ROLE_LABELS = {
  plant_manager: 'Plant Manager (Pengawas)',
  plant_head: 'Kepala Pelaksana (SPV)',
  weighing_admin: 'Admin Timbangan (Anggota)',
  viewer: 'Pelihat',
}

export const ROLE_OPTIONS = Object.entries(ROLE_LABELS).map(([value, label]) => ({ value, label }))
