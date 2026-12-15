-- +goose Up
-- +goose StatementBegin

-- The PM workflow review's own contact page (FSD FR-PMW-15, owner's
-- decision of 2026-12-15). The survey shows no email address; a
-- respondent with a question, or who wants their response removed,
-- writes through ContactService.SubmitContact under a category of its
-- own, and a removal request names the response by its user_id.
--
-- The handler stores these rows with no user_id, no ip_hash and an
-- empty user_agent: the survey promises anonymity, and a message that
-- names a user_id must not carry what would tie the response to a
-- network, a device or a member account.

ALTER TYPE support_category ADD VALUE IF NOT EXISTS 'pm_workflow';

ALTER TABLE support_messages
  ADD COLUMN pmw_respondent_id text
    CONSTRAINT support_messages_pmw_respondent_id_shape
    CHECK (pmw_respondent_id ~ '^pmw_[a-z2-7]{12}$');

COMMENT ON COLUMN support_messages.pmw_respondent_id IS
  'The PM workflow review response a pm_workflow message is about, as its '
  'user_id, when the sender gave one. Not a foreign key, on purpose: a '
  'withdrawal deletes the response, and the request that asked for it '
  'must outlive it.';

CREATE INDEX IF NOT EXISTS idx_support_messages_pmw_respondent
  ON support_messages (pmw_respondent_id)
  WHERE pmw_respondent_id IS NOT NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS idx_support_messages_pmw_respondent;

ALTER TABLE support_messages
  DROP COLUMN IF EXISTS pmw_respondent_id;

-- Postgres cannot DROP a value from an enum type; leaving
-- 'pm_workflow' as a permitted value has no cost.

-- +goose StatementEnd
