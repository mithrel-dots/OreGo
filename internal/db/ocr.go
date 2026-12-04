package db

import (
	"context"
	"database/sql"
	"fmt"
)

// OCRResult describes an attempted scan. A successful empty scan is complete.
type OCRResult struct {
	Text   string
	Failed bool
}

// PendingImage identifies a saved image that has no completed scan.
type PendingImage struct {
	ID   int64
	Path string
}

// PendingOCR snapshots the work for one pass, including previously failed scans.
func (s *Store) PendingOCR(ctx context.Context) ([]PendingImage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,file_path FROM screenshots
 WHERE NOT EXISTS (SELECT 1 FROM screenshot_ocr WHERE rowid=screenshots.id)
 ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("query pending OCR scans: %w", err)
	}
	defer rows.Close()
	var images []PendingImage
	for rows.Next() {
		var image PendingImage
		if err := rows.Scan(&image.ID, &image.Path); err != nil {
			return nil, fmt.Errorf("read pending OCR scan: %w", err)
		}
		images = append(images, image)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pending OCR scans: %w", err)
	}
	return images, nil
}

// RecordOCR commits a scan and skips images deleted since the pass began.
func (s *Store) RecordOCR(ctx context.Context, id int64, result OCRResult) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	saved, err := writeOCR(tx, id, result)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit OCR scan: %w", err)
	}
	return saved, nil
}

func writeOCR(tx *sql.Tx, id int64, result OCRResult) (bool, error) {
	var res sql.Result
	var err error
	if result.Failed {
		res, err = tx.Exec(`INSERT OR REPLACE INTO ocr_failures(screenshot_id)
 SELECT id FROM screenshots WHERE id=?`, id)
	} else {
		res, err = tx.Exec(`INSERT INTO screenshot_ocr(rowid,text)
 SELECT id,? FROM screenshots WHERE id=?`, result.Text, id)
	}
	if err != nil {
		return false, fmt.Errorf("record OCR result: %w", err)
	}
	count, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if !result.Failed && count > 0 {
		if _, err := tx.Exec("DELETE FROM ocr_failures WHERE screenshot_id=?", id); err != nil {
			return false, fmt.Errorf("clear previous OCR failure: %w", err)
		}
	}
	return count > 0, nil
}
