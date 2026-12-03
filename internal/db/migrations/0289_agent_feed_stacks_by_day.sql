-- A stack now holds one day's cards, the day in the person's zone: each stack
-- that is not already a day's coding questions becomes one stack for each day
-- its cards were posted on. Ideas stack too, a day of them in one stack titled
-- for the day in the person's language. A zone the database does not know
-- counts as UTC.
WITH "card" AS (
    SELECT "item"."id",
        ("item"."created_at" AT TIME ZONE (CASE WHEN "zone"."name" IS NULL THEN 'UTC' ELSE "person"."timezone" END))::date AS "posted_on",
        lower(split_part(split_part(COALESCE(NULLIF("agent"."language", ''), NULLIF("person"."locale", ''), "person"."locale_seen"), '-', 1), '_', 1)) AS "language"
    FROM "agent_feed_item" AS "item"
    JOIN "agent" ON "agent"."id" = "item"."agent_id"
    JOIN "user" AS "person" ON "person"."id" = "item"."user_id"
    LEFT JOIN pg_timezone_names AS "zone" ON "zone"."name" = "person"."timezone"
    WHERE ("item"."feed_stack_key" <> '' AND "item"."feed_stack_key" NOT LIKE 'coding:%')
        OR ("item"."feed_stack_key" = '' AND "item"."feed_item_kind" = 'idea')
)
UPDATE "agent_feed_item" AS "item"
SET "feed_stack_key" = CASE WHEN "item"."feed_stack_key" = '' THEN 'idea' ELSE "item"."feed_stack_key" END
        || '@' || to_char("card"."posted_on", 'YYYY-MM-DD'),
    "feed_stack_title" = CASE
        WHEN "item"."feed_stack_key" <> '' THEN "item"."feed_stack_title"
        WHEN "card"."language" = 'zh' THEN '想法，' || to_char("card"."posted_on", 'FMMM') || '月' || to_char("card"."posted_on", 'FMDD') || '日 周'
            || (ARRAY['日', '一', '二', '三', '四', '五', '六'])[extract(dow FROM "card"."posted_on")::int + 1]
        WHEN "card"."language" = 'ja' THEN 'アイデア、' || to_char("card"."posted_on", 'FMMM') || '月' || to_char("card"."posted_on", 'FMDD') || '日('
            || (ARRAY['日', '月', '火', '水', '木', '金', '土'])[extract(dow FROM "card"."posted_on")::int + 1] || ')'
        ELSE 'Ideas, ' || to_char("card"."posted_on", 'Dy Mon FMDD')
    END
FROM "card"
WHERE "item"."id" = "card"."id";
