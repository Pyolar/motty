package store

import (
	"encoding/json"
	"motty/internal/ai/usage"
)

func (s *Store) RecordUsage(id int64, r usage.Record) error {
	b, e := json.Marshal(r)
	if e != nil {
		return e
	}
	_, e = s.db.Exec("INSERT INTO usage_records VALUES(?,?,?) ON CONFLICT(request_id) DO NOTHING", r.ID, id, string(b))
	return e
}
func (s *Store) Usage(id int64) ([]usage.Record, error) {
	rows, e := s.db.Query("SELECT data FROM usage_records WHERE conversation_id=? ORDER BY rowid", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var records []usage.Record
	for rows.Next() {
		var r usage.Record
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &r); e != nil {
			return nil, e
		}
		records = append(records, r)
	}
	return records, rows.Err()
}
