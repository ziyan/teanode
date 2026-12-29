DROP TABLE "agent_channel";
DELETE FROM "agent_idea" WHERE "idea_kind" = 'catalog' AND "idea_key" = 'chat_channel';

UPDATE "configuration"
SET "value" = regexp_replace("value", '(^features:\n(    [[:alnum:]]+: (true|false)\n)*)    chatApps: (true|false)\n', '\1', 'n'),
    "modified_at" = now()
WHERE "key" = 'agent' AND "value" ~ '(?n)^    chatApps: (true|false)$';
