-- 0152: the staged planning wizard (SWARMERY_PLANNING_STAGES).
--
-- stage names the stage a staged wizard is writing or holding for review:
-- spec | plan | phases. '' is the one-shot wizard (PROCEED → PLAN SAVED → done),
-- which every pre-existing row keeps.
--
-- stage_turn_id is the turns.id of the planner reply that last closed a stage.
-- After an approve or a return that reply is still the session's newest
-- assistant turn, and re-ingesting it must not close the stage that has just
-- (re)started — only a newer reply may. NULL until a stage has closed.
ALTER TABLE planning_sessions ADD COLUMN stage TEXT NOT NULL DEFAULT '';
ALTER TABLE planning_sessions ADD COLUMN stage_turn_id INTEGER;
