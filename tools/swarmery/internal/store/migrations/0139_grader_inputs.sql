-- 0139: what each grader was shown, recorded beside its verdict
-- (review-independence phase 2, runcore.GraderInputs). A grader — the phase
-- reviewer and the phase verifier — is shown the phase doc through graderDoc
-- (internal/phaserun/grader_doc.go); this records which sections were removed,
-- the diff base, the hints added to the prompt, the model and the prompt's
-- sha256, so a verdict can be read against its inputs:
--
--   phase_reviews.inputs_json      — every phase review that started; '{}' for
--                                    a review written before this migration, a
--                                    review that never started, or a plan review.
--   verification_runs.inputs_json  — a phase verification whose verifier
--                                    started; '{}' for a cache hit, a run that
--                                    stopped before the verifier started, a
--                                    board card, or a row from before.
--
-- Rollback: ALTER TABLE phase_reviews DROP COLUMN inputs_json;
--           ALTER TABLE verification_runs DROP COLUMN inputs_json;
ALTER TABLE phase_reviews     ADD COLUMN inputs_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE verification_runs ADD COLUMN inputs_json TEXT NOT NULL DEFAULT '{}';
