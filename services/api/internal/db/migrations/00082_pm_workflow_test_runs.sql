-- +goose Up
-- Test runs as a lane of their own (FSD FR-PMW-14, owner's request of
-- 2026-12-15: tests must never mix with real data). A response is a
-- test run when pmw_respondents.is_synthetic is set, by the test link
-- when it was submitted or by the owner afterwards. Marking one either
-- way is kept in its history beside the curation judgements, so kind
-- says which a history row is. On a test or real row, status and reason
-- are the verdict the response already had: marking it does not review
-- it.
ALTER TABLE pmw_review_events
  ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'review'
  CONSTRAINT pmw_review_events_kind_ck CHECK (kind IN ('review', 'test', 'real'));

COMMENT ON COLUMN pmw_review_events.kind IS
  'review: a curation judgement. test or real: the response was marked as a test run, or as a real response.';

-- +goose Down
ALTER TABLE pmw_review_events DROP COLUMN IF EXISTS kind;
