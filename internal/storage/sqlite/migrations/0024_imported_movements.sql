ALTER TABLE imported_entries ADD COLUMN file_name TEXT NOT NULL DEFAULT '';
ALTER TABLE imported_entries ADD COLUMN description TEXT NOT NULL DEFAULT '';
ALTER TABLE imported_entries ADD COLUMN payment_method TEXT NOT NULL DEFAULT '';
