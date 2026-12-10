-- 0149: verify_accept — the operator's acceptance of an inconclusive verdict.
--
-- An inconclusive verdict says the verifier could not conclude; it is not
-- evidence about the work. When re-grading is pointless (the work already
-- landed, the verifier keeps timing out on unchanged work) the operator may
-- accept the phase without a verdict, giving a reason. The verdict itself is
-- never rewritten: the acceptance sits beside it.
--
--   verify_accepted_at    when the operator accepted (UTC, RFC 3339 millis).
--   verify_accept_reason  the reason they gave (non-empty when set).
--
-- Written only by POST /api/epics/{taskId}/phases/{phaseId}/verify/accept, and
-- only while verify_verdict = 'inconclusive'. Cleared by every later verdict
-- stamp (internal/verify): an acceptance answers one verdict, not the next.
ALTER TABLE epic_phases ADD COLUMN verify_accepted_at TEXT;
ALTER TABLE epic_phases ADD COLUMN verify_accept_reason TEXT;
