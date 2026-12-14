package repository

import "gorm.io/gorm"

// Advance the revision even for association-only edits. The caller updates
// the associations in the same transaction after this conditional write.
func updateAtRevision(db *gorm.DB, id uint, revision int64, values map[string]any, conflict error) error {
	values["revision"] = gorm.Expr("revision + 1")
	res := db.Where("id = ? AND revision = ?", id, revision).Updates(values)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return conflict
	}
	return nil
}
