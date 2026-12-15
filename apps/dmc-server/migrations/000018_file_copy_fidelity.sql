ALTER TABLE file_transfers ADD COLUMN collision_strategy TEXT NOT NULL DEFAULT '';
ALTER TABLE file_copy_jobs ADD COLUMN collision_strategy TEXT NOT NULL DEFAULT '';
ALTER TABLE file_copy_jobs ADD COLUMN incompatible_name_strategy TEXT NOT NULL DEFAULT 'skip';
