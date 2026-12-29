-- The idea row is gone after 0296. Match the words stored together on each offer.
DELETE FROM "agent_feed_item"
WHERE "feed_item_kind" = 'idea'
  AND "feed_source_kind" = 'speak_first'
  AND "feed_source_id" = 'idea'
  AND "coalesce_key" LIKE 'idea:%'
  AND "chosen_choice_key" IS NULL
  AND "chosen_at" IS NULL
  AND "dismissed_at" IS NULL
  AND "resolved_at" IS NULL
  AND ("expires_at" IS NULL OR "expires_at" > now())
  AND ("title", "body") IN (
      ('Talk to me from a chat app on your phone.',
       'Link a chat app under Connections in your agent''s settings and talk to me from it, with the same memory and tools as here.'),
      ('スマホのチャットアプリから話しかけてください。',
       'エージェント設定の「接続」でチャットアプリを連携すると、ここと同じ記憶とツールでそこから話せます。'),
      ('在手机的聊天应用里和我对话。',
       '在助手设置的“连接”中关联一个聊天应用，就能在那里和我对话，记忆和工具与这里相同。')
  );
