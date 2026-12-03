package store

import (
	"encoding/json"
	"strconv"
	"strings"
)

// 1:1 chat message types the client sends in 3001 (libgame NaAvatarChatBubbleCell::InitUI: 1 text, 102 and 103 action
// bubbles, 201 photo). chat_messages has no type column (no schema change): a text message is stored as its text, any other
// as chatMark + type + chatMark + msg. A text never holds chatMark (the send refuses it), so the form cannot be forged.
const (
	ChatTypeText    = 1
	ChatTypeAction  = 102
	ChatTypeEffect  = 103
	ChatTypePhoto   = 201
	chatMark        = "\x1e"
	chatPhotoMsgMax = 512
)

// ChatTextOK reports whether a text message may be stored as it is: it must not hold the type mark.
func ChatTextOK(text string) bool { return !strings.Contains(text, chatMark) }

// EncodeChatMsg is the stored text of a message of type typ.
func EncodeChatMsg(typ int, msg string) string {
	if typ == ChatTypeText {
		return msg
	}
	return chatMark + strconv.Itoa(typ) + chatMark + msg
}

// DecodeChatMsg is the type and msg of a stored text. A text that is not in the marked form is a text message.
func DecodeChatMsg(stored string) (typ int, msg string) {
	rest, ok := strings.CutPrefix(stored, chatMark)
	if !ok {
		return ChatTypeText, stored
	}
	t, m, ok := strings.Cut(rest, chatMark)
	n, err := strconv.Atoi(t)
	if !ok || err != nil {
		return ChatTypeText, stored
	}
	return n, m
}

// ChatPhotoRef reads the msg of a photo message, {"name":..,"oid":..,"ctime":<int>} as the client builds it, and returns the
// picture's oid and ctime. The oid must be sender's own key (userid_ctime, the diary naming), so a message can only name a
// file its sender could have uploaded.
func ChatPhotoRef(sender, msg string) (oid, ctime string, ok bool) {
	if len(msg) > chatPhotoMsgMax {
		return "", "", false
	}
	var m struct {
		OID   string      `json:"oid"`
		CTime json.Number `json:"ctime"`
	}
	if json.Unmarshal([]byte(msg), &m) != nil {
		return "", "", false
	}
	ctime = m.CTime.String()
	if m.OID != sender+"_"+ctime || !ValidDiaryMediaTuple(sender, ctime, m.OID) {
		return "", "", false
	}
	return m.OID, ctime, true
}

// ChatPhotoFile is the stored picture file (diary folder) a photo message of sender names.
func ChatPhotoFile(sender, msg string) (string, bool) {
	oid, ctime, ok := ChatPhotoRef(sender, msg)
	if !ok {
		return "", false
	}
	return MediaFileName(sender, ctime, oid), true
}

// ChatPhotoExists reports whether sender has uploaded the chat picture a photo msg names.
func ChatPhotoExists(sender, msg string) bool {
	file, ok := ChatPhotoFile(sender, msg)
	if !ok {
		return false
	}
	row, found, err := MediaRowByFile(file)
	return err == nil && found && row.Kind == MediaDiary && row.Owner == sender
}

// ChatPlain is the readable one-line form of a stored message for staff pages and reports.
func ChatPlain(stored string) string {
	typ, msg := DecodeChatMsg(stored)
	switch typ {
	case ChatTypeText:
		return msg
	case ChatTypeAction, ChatTypeEffect:
		return "[sticker] " + msg
	case ChatTypePhoto:
		return "[photo]"
	}
	return "[type " + strconv.Itoa(typ) + "]"
}
