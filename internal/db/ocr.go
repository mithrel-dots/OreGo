package db

import "fmt"

// PendingOCR maps capture IDs to image paths that have no completed scan.
func (s *Store) PendingOCR() (map[int64]string, error) {
	return s.paths(`SELECT id, file_path FROM screenshots
		WHERE NOT EXISTS (SELECT 1 FROM screenshot_ocr WHERE rowid = screenshots.id)`)
}

// RecordOCR indexes recognized text and marks the scan complete, even when the
// text is empty. Recording twice is harmless, and a screenshot deleted since
// the scan began is skipped.
func (s *Store) RecordOCR(id int64, text string) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO screenshot_ocr(rowid, text) SELECT id, ? FROM screenshots WHERE id = ?", text, id)
	if err != nil {
		return fmt.Errorf("record OCR text: %w", err)
	}
	return nil
}
