package export

import (
	"fmt"
	"os"
	"testing"

	"github.com/afumu/wetrace/internal/model"
)

// TestShiliWriteContractFixture writes a synthetic 120-message two-person conversation
// (with system rows) for the Node contract check. It runs only when SHILI_FIXTURE_OUT is set.
func TestShiliWriteContractFixture(t *testing.T) {
	out := os.Getenv("SHILI_FIXTURE_OUT")
	if out == "" {
		t.Skip("SHILI_FIXTURE_OUT not set")
	}
	var msgs []*model.Message
	for i := 1; i <= 120; i++ {
		id := int64(i)
		switch i % 6 {
		case 1:
			msgs = append(msgs, shiliText(id, true, "me_wxid", "Alice", fmt.Sprintf("我的文字消息 %d", i)))
		case 2:
			msgs = append(msgs, shiliText(id, false, "peer_wxid", "Bob", fmt.Sprintf("对方的文字消息 %d", i)))
		case 3:
			msgs = append(msgs, &model.Message{Seq: id, Time: shiliAt(id), Sender: "me_wxid", SenderName: "Alice", IsSelf: true, Type: model.MessageTypeImage, Content: "img"})
		case 4:
			msgs = append(msgs, &model.Message{Seq: id, Time: shiliAt(id), Sender: "peer_wxid", SenderName: "Bob", Type: model.MessageTypeVoice, Contents: map[string]interface{}{"voiceText": fmt.Sprintf("语音转写 %d", i)}})
		case 5:
			msgs = append(msgs, &model.Message{Seq: id, Time: shiliAt(id), Sender: "me_wxid", SenderName: "Alice", IsSelf: true, Type: model.MessageTypeShare, SubType: model.MessageSubTypeQuote, Content: fmt.Sprintf("引用回复 %d", i), Contents: map[string]interface{}{"refer": &model.Message{Type: model.MessageTypeText, Content: "被引用的原话"}}})
		case 0:
			msgs = append(msgs, shiliText(id, false, "peer_wxid", "Bob", fmt.Sprintf("对方的回复 %d", i)))
		}
		if i%30 == 0 {
			msgs = append(msgs, &model.Message{Seq: id, Time: shiliAt(id), Type: model.MessageTypeSystem, Content: "system notice"})
		}
	}
	data, sum, err := BuildShiliChat("peer_wxid", "Bob", msgs, shiliLoc)
	if err != nil {
		t.Fatalf("fixture export failed: %v", err)
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	t.Logf("wrote %s: total=%d exported=%d omitted=%v user=%q assistant=%q", out, sum.Total, sum.Exported, sum.Omitted, sum.UserAlias, sum.AssistantAlias)
}
