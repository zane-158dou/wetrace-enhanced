package export

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/afumu/wetrace/internal/model"
)

var shiliLoc = time.FixedZone("CST", 8*3600)

// shiliAt gives each synthetic message a distinct minute so created_at is predictable.
func shiliAt(id int64) time.Time {
	return time.Date(2026, 1, 1, 12, 0, 0, 0, shiliLoc).Add(time.Duration(id) * time.Minute)
}

func shiliText(id int64, self bool, sender, name, content string) *model.Message {
	return &model.Message{Seq: id, Time: shiliAt(id), Talker: "peer_wxid", Sender: sender, SenderName: name, IsSelf: self, Type: model.MessageTypeText, Content: content}
}

func shiliDecode(t *testing.T, data []byte) shiliEnvelope {
	t.Helper()
	var env shiliEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	return env
}

func TestShiliPrivateChatShape(t *testing.T) {
	msgs := []*model.Message{
		shiliText(1, true, "me_wxid", "Alice", "想买一本书"),
		shiliText(2, false, "peer_wxid", "Bob", "我也喜欢读书"),
		{Seq: 3, Time: shiliAt(3), Sender: "peer_wxid", SenderName: "Bob", Type: model.MessageTypeVoice, Contents: map[string]interface{}{"voiceText": "语音转写文字"}},
		{Seq: 4, Time: shiliAt(4), Sender: "me_wxid", SenderName: "Alice", IsSelf: true, Type: model.MessageTypeShare, SubType: model.MessageSubTypeQuote, Content: "同意", Contents: map[string]interface{}{"refer": &model.Message{Type: model.MessageTypeText, Content: "原话"}}},
		{Seq: 5, Time: shiliAt(5), Sender: "peer_wxid", SenderName: "Bob", Type: model.MessageTypeImage, Content: "img"},
		{Seq: 6, Time: shiliAt(6), Type: model.MessageTypeSystem, Content: "system notice"},
		shiliText(7, false, "peer_wxid", "Bob", "   "),
	}

	data, sum, err := BuildShiliChat("peer_wxid", "Bob", msgs, shiliLoc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	env := shiliDecode(t, data)
	if env.BlobType != "chat" {
		t.Fatalf("blob_type = %q, want chat", env.BlobType)
	}
	recs := env.BlobData.Messages
	if len(recs) != 5 {
		t.Fatalf("exported %d records, want 5", len(recs))
	}

	if recs[0].Role != "user" || recs[0].Alias != "Alice" || recs[0].SenderID != "me_wxid" || recs[0].Content != "想买一本书" {
		t.Errorf("self record wrong: %+v", recs[0])
	}
	if recs[0].CreatedAt != "2026-01-01T12:01:00+08:00" {
		t.Errorf("created_at = %q, want offset-aware RFC3339 in the export zone", recs[0].CreatedAt)
	}
	if recs[1].Role != "assistant" || recs[1].Alias != "Bob" {
		t.Errorf("peer record wrong: %+v", recs[1])
	}
	if recs[2].Content != "语音转写文字" || !recs[2].VoiceTranscript || recs[2].Type != "" {
		t.Errorf("voice transcript must be textual and marked as a transcript: %+v", recs[2])
	}
	if recs[3].Role != "user" || recs[3].Content != "同意" || recs[3].QuotedContent != "原话" {
		t.Errorf("quote must keep the reply and the quoted original separately: %+v", recs[3])
	}
	if recs[4].Type != "non_text" || recs[4].Content != "[图片]" {
		t.Errorf("image must be non_text with a placeholder, got %+v", recs[4])
	}
	for i, r := range recs {
		if r.SourceRow != i+1 {
			t.Errorf("record %d source_row = %d, want %d", i, r.SourceRow, i+1)
		}
	}
	if sum.Total != 7 || sum.Exported != 5 || sum.Omitted["system"] != 1 || sum.Omitted["empty"] != 1 {
		t.Errorf("summary = %+v", sum)
	}
	if sum.UserAlias != "Alice" || sum.AssistantAlias != "Bob" {
		t.Errorf("aliases = %q / %q", sum.UserAlias, sum.AssistantAlias)
	}
}

func TestShiliInventsNoNativeIDs(t *testing.T) {
	msgs := []*model.Message{shiliText(1, true, "me_wxid", "Alice", "hi"), shiliText(2, false, "peer_wxid", "Bob", "hello")}
	data, _, err := BuildShiliChat("peer_wxid", "Bob", msgs, shiliLoc)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"serverId", "replyToServerId", "localId", "sortSeq"} {
		if strings.Contains(string(data), key) {
			t.Errorf("output must not invent %s", key)
		}
	}
}

func TestShiliRejectsGroupChat(t *testing.T) {
	if _, _, err := BuildShiliChat("123@chatroom", "Group", []*model.Message{shiliText(1, true, "me", "Alice", "hi")}, shiliLoc); !errors.Is(err, ErrShiliGroupChat) {
		t.Errorf("group talker: err = %v, want ErrShiliGroupChat", err)
	}
	group := shiliText(1, false, "peer_wxid", "Bob", "hi")
	group.IsChatRoom = true
	if _, _, err := BuildShiliChat("peer_wxid", "Bob", []*model.Message{group}, shiliLoc); !errors.Is(err, ErrShiliGroupChat) {
		t.Errorf("group message flag: err = %v, want ErrShiliGroupChat", err)
	}
}

func TestShiliRejectsThirdSender(t *testing.T) {
	msgs := []*model.Message{
		shiliText(1, false, "peer_wxid", "Bob", "hi"),
		shiliText(2, false, "third_wxid", "Carol", "hello from someone else"),
	}
	_, _, err := BuildShiliChat("peer_wxid", "Bob", msgs, shiliLoc)
	if err == nil || !strings.Contains(err.Error(), "多个发送者") {
		t.Errorf("two senders on one side: err = %v, want a rejection", err)
	}
}

func TestShiliUnknownSenderKeepsKnownDirection(t *testing.T) {
	msgs := []*model.Message{shiliText(1, true, "", "", "no sender id"), shiliText(2, false, "peer_wxid", "Bob", "hi")}
	data, _, err := BuildShiliChat("peer_wxid", "Bob", msgs, shiliLoc)
	if err != nil {
		t.Fatalf("known direction must still export: %v", err)
	}
	recs := shiliDecode(t, data).BlobData.Messages
	if recs[0].Role != "user" || recs[0].SenderID != "" {
		t.Errorf("unknown sender must stay empty, not be guessed: %+v", recs[0])
	}
}

func TestShiliVoiceWithoutTranscriptIsNonText(t *testing.T) {
	msgs := []*model.Message{
		shiliText(1, true, "me_wxid", "Alice", "hi"),
		{Seq: 2, Time: shiliAt(2), Sender: "peer_wxid", SenderName: "Bob", Type: model.MessageTypeVoice},
	}
	data, _, err := BuildShiliChat("peer_wxid", "Bob", msgs, shiliLoc)
	if err != nil {
		t.Fatal(err)
	}
	rec := shiliDecode(t, data).BlobData.Messages[1]
	if rec.Type != "non_text" || rec.Content != "[语音]" || rec.VoiceTranscript {
		t.Errorf("voice without transcript must be a non_text placeholder: %+v", rec)
	}
}

func TestShiliRejectsOnlySystemMessages(t *testing.T) {
	msgs := []*model.Message{{Seq: 1, Time: shiliAt(1), Type: model.MessageTypeSystem, Content: "x"}}
	if _, _, err := BuildShiliChat("peer_wxid", "Bob", msgs, shiliLoc); err == nil {
		t.Error("an export with no text messages must be rejected")
	}
}

func TestShiliMessageLimit(t *testing.T) {
	exact := make([]*model.Message, 0, shiliMaxMessages)
	for i := 0; i < shiliMaxMessages; i++ {
		exact = append(exact, shiliText(int64(i+1), i%2 == 0, map[bool]string{true: "me_wxid", false: "peer_wxid"}[i%2 == 0], "", "m"))
	}
	if _, _, err := BuildShiliChat("peer_wxid", "Bob", exact, shiliLoc); err != nil {
		t.Errorf("exactly %d messages must export: %v", shiliMaxMessages, err)
	}
	over := append(exact, shiliText(int64(shiliMaxMessages+1), true, "me_wxid", "", "m"))
	if _, _, err := BuildShiliChat("peer_wxid", "Bob", over, shiliLoc); err == nil {
		t.Errorf("%d messages must be rejected, never truncated", shiliMaxMessages+1)
	}
}

func TestShiliMessageSizeCountsUTF16Units(t *testing.T) {
	// U+1F600 is one rune but two UTF-16 code units, which is what the web importer counts.
	atLimit := strings.Repeat("😀", shiliMaxMessageUnits/2)
	if _, _, err := BuildShiliChat("peer_wxid", "Bob", []*model.Message{shiliText(1, false, "peer_wxid", "Bob", atLimit)}, shiliLoc); err != nil {
		t.Errorf("message at the UTF-16 limit must export: %v", err)
	}
	overLimit := strings.Repeat("😀", shiliMaxMessageUnits/2+1)
	if _, _, err := BuildShiliChat("peer_wxid", "Bob", []*model.Message{shiliText(1, false, "peer_wxid", "Bob", overLimit)}, shiliLoc); err == nil {
		t.Error("message over the UTF-16 limit must be rejected, not truncated")
	}
}
