-- Ideas stand alone again, and a stack holds every day's cards of its key.
UPDATE "agent_feed_item" SET "feed_stack_key" = '', "feed_stack_title" = ''
WHERE "feed_item_kind" = 'idea' AND "feed_stack_key" LIKE 'idea@%';
UPDATE "agent_feed_item" SET "feed_stack_key" = regexp_replace("feed_stack_key", '@[0-9]{4}-[0-9]{2}-[0-9]{2}$', '')
WHERE "feed_stack_key" ~ '@[0-9]{4}-[0-9]{2}-[0-9]{2}$';
