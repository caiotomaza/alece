ALTER TABLE expenses ADD COLUMN category TEXT NOT NULL DEFAULT ''
 CHECK(category IN ('','Essential','Strategic','Optional'));