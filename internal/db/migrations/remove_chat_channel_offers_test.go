package migrations_test

import (
	"os"
	"testing"

	"github.com/ziyan/teanode/internal/db/dbtest"
)

func TestRemoveChatChannelOffers(t *testing.T) {
	t.Parallel()

	database, releaseDatabase := dbtest.AcquireDatabase(t)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		t.Fatal(err)
	}
	userId := dbtest.CreateUser(t, database, "idea-offers")
	dbtest.Exec(t, database, `INSERT INTO "agent" (id, user_id, created_at, modified_at)
		VALUES ('assistant', '`+userId+`', now(), now())`)
	const title = "Talk to me from a chat app on your phone."
	const body = "Link a chat app under Connections in your agent''s settings and talk to me from it, with the same memory and tools as here."
	dbtest.Exec(t, database, `INSERT INTO agent_feed_item
		(id, agent_id, user_id, feed_item_kind, feed_source_kind, feed_source_id, coalesce_key, title, body,
		 chosen_choice_key, chosen_at, dismissed_at, resolved_at, expires_at, created_at, updated_at)
		SELECT card_id, 'assistant', '`+userId+`', 'idea', source_kind, 'idea', 'idea:' || card_id, headline, instructions,
			CASE WHEN card_id = 'answered' THEN 'start' END,
			CASE WHEN card_id = 'answered' THEN now() END,
			CASE WHEN card_id = 'dismissed' THEN now() END,
			CASE WHEN card_id = 'resolved' THEN now() END,
			CASE WHEN card_id = 'expired' THEN now() END, now(), now()
		FROM (VALUES
			('english', 'speak_first', '`+title+`', '`+body+`'),
			('japanese', 'speak_first', 'スマホのチャットアプリから話しかけてください。', 'エージェント設定の「接続」でチャットアプリを連携すると、ここと同じ記憶とツールでそこから話せます。'),
			('chinese', 'speak_first', '在手机的聊天应用里和我对话。', '在助手设置的“连接”中关联一个聊天应用，就能在那里和我对话，记忆和工具与这里相同。'),
			('other', 'speak_first', 'Plan a walk.', 'Choose a route.'),
			('personal', 'speak_first', '`+title+` After work.', '`+body+`'),
			('different-body', 'speak_first', '`+title+`', 'Use my own app.'),
			('copied', 'agent', '`+title+`', '`+body+`'),
			('answered', 'speak_first', '`+title+`', '`+body+`'),
			('dismissed', 'speak_first', '`+title+`', '`+body+`'),
			('resolved', 'speak_first', '`+title+`', '`+body+`'),
			('expired', 'speak_first', '`+title+`', '`+body+`')
		) AS offers(card_id, source_kind, headline, instructions)`)

	for _, filename := range []string{"0297_remove_chat_channel_offers.sql", "0297_remove_chat_channel_offers.reverse.sql"} {
		statement, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		dbtest.Exec(t, database, string(statement))
		remainingIds := dbtest.QueryString(t, database, `SELECT string_agg(id, ',' ORDER BY id) FROM agent_feed_item`)
		if remainingIds != "answered,copied,different-body,dismissed,expired,other,personal,resolved" {
			t.Errorf("after %s, remaining cards: %s", filename, remainingIds)
		}
	}
}
