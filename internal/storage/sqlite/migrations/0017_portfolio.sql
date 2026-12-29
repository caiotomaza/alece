CREATE TABLE portfolio_entries (
 profile_id TEXT NOT NULL REFERENCES profiles(id),
 id TEXT NOT NULL,
 document TEXT NOT NULL CHECK(json_valid(document)),
 PRIMARY KEY(profile_id,id)
) STRICT;
CREATE TABLE reserve_terms (
 profile_id TEXT NOT NULL REFERENCES profiles(id),
 competence TEXT NOT NULL,
 months INTEGER NOT NULL CHECK(months BETWEEN 0 AND 1200),
 PRIMARY KEY(profile_id,competence)
) STRICT;
INSERT INTO reserve_terms
 SELECT p.profile_id,p.competence,CAST(json_extract(p.document,'$.Months') AS INTEGER)
 FROM monthly_plans p WHERE p.revision=(SELECT MAX(q.revision) FROM monthly_plans q WHERE q.profile_id=p.profile_id AND q.competence=p.competence)
 AND json_extract(p.document,'$.Months')>0;
