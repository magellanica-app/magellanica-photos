package api

import (
	"net/http"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
)

// maxReserveBytes bounds the reserve an administrator can set, 1 PiB.
const maxReserveBytes = 1 << 50

type storageSettingsJSON struct {
	ReserveBytes int64 `json:"reserveBytes"`
	// MinReserveBytes is the reserve set in the environment, which the setting cannot go below.
	MinReserveBytes int64        `json:"minReserveBytes"`
	Volumes         []volumeJSON `json:"volumes"`
	Backup          *backupJSON  `json:"backup"`
}

type backupJSON struct {
	ReportedAt    time.Time  `json:"reportedAt"`
	Running       bool       `json:"running"`
	ReportsDumps  bool       `json:"reportsDumps"`
	LastDumpAt    *time.Time `json:"lastDumpAt"`
	LastDumpBytes *int64     `json:"lastDumpBytes"`
}

// volumeJSON is one filesystem and the components that use it.
type volumeJSON struct {
	Components []string `json:"components"`
	FreeBytes  *int64   `json:"freeBytes"`
	TotalBytes *int64   `json:"totalBytes"`
	State      string   `json:"state"`
	// BackupSkippedAt is when a backup was put off for lack of room, while it still waits.
	BackupSkippedAt *time.Time `json:"backupSkippedAt"`
}

// stateRank orders the states of the components of one filesystem: the row shows the worst.
var stateRank = map[string]int{disk.StateReadOnly: 0, disk.StateUnknown: 1, disk.StateOK: 2, disk.StateLow: 3, disk.StateFull: 4}

// volumeRows puts the components that share a filesystem into one row. The figures of different
// rows may still overlap, as datasets of one ZFS pool share its space, so they are never added up.
func volumeRows(volumes []disk.Volume) []volumeJSON {
	rows := []volumeJSON{}
	byDevice := map[string]int{}
	for _, v := range volumes {
		i, ok := byDevice[v.Device]
		if !ok || v.Device == "" {
			row := volumeJSON{State: v.State}
			if v.Total > 0 {
				row.FreeBytes, row.TotalBytes = &v.Free, &v.Total
			}
			rows = append(rows, row)
			i = len(rows) - 1
			byDevice[v.Device] = i
		}
		rows[i].Components = append(rows[i].Components, v.Component)
		if stateRank[v.State] > stateRank[rows[i].State] {
			rows[i].State = v.State
		}
		if v.SkippedAt != nil {
			rows[i].BackupSkippedAt = v.SkippedAt
		}
	}
	return rows
}

func (s *server) writeStorageSettings(w http.ResponseWriter, r *http.Request) {
	volumes, reserve, err := s.Disk.Volumes(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	status, err := s.Disk.Backup(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	var backup *backupJSON
	if status != nil {
		backup = &backupJSON{status.ReportedAt, status.Running, status.Dumps, status.LastDumpAt, status.LastDumpBytes}
	}
	writeJSON(w, http.StatusOK, storageSettingsJSON{ReserveBytes: reserve, MinReserveBytes: s.Disk.MinReserve, Volumes: volumeRows(volumes), Backup: backup})
}

func (s *server) getStorageSettings(w http.ResponseWriter, r *http.Request) {
	s.writeStorageSettings(w, r)
}

func (s *server) updateStorageSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ReserveBytes *int64 `json:"reserveBytes"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.ReserveBytes == nil || *req.ReserveBytes < 0 || *req.ReserveBytes > maxReserveBytes {
		writeError(w, http.StatusBadRequest, "reserveBytes must be a number of bytes")
		return
	}
	if _, err := s.Queries.UpdateStorageSettings(r.Context(), *req.ReserveBytes); err != nil {
		internalError(w, r, err)
		return
	}
	s.writeStorageSettings(w, r)
}
