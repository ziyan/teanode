-- A goal carries one emoji, chosen by the agent when it starts the goal or
-- by the person, shown before its title. A goal that has none (every goal
-- that exists now) is shown with one chosen from its words when it is read.
ALTER TABLE "agent_conversation"
    ADD COLUMN "goal_emoji" text NOT NULL DEFAULT '';
