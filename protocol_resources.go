package iuv

import (
	"encoding/json"
	"mime"
	"strings"
)

// Resource IDs are opaque path segments. Never interpret an ID as a URL or path.
func validResponseID(id string) bool {
	if len(id) == 0 || len(id) > 256 {
		return false
	}
	for _, r := range id {
		if !responseIDRune(r) {
			return false
		}
	}
	return true
}

func responseIDRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-'
}

func namesResponseID(message, id string) bool {
	id = strings.ToLower(id)
	for token := range strings.FieldsFuncSeq(message, func(r rune) bool { return !responseIDRune(r) }) {
		if token == id {
			return true
		}
	}
	return false
}

func parseDeletion(contentType string, body []byte, id string) observation {
	o := observation{Error: "invalid response deletion acknowledgement"}
	media, _, _ := mime.ParseMediaType(contentType)
	if media != "" && media != "application/json" && !strings.HasSuffix(media, "+json") {
		return o
	}
	var data struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Deleted bool   `json:"deleted"`
	}
	if json.Unmarshal(body, &data) == nil && data.ID == id && data.Object == "response.deleted" && data.Deleted {
		o.Valid, o.Error = true, ""
	}
	return o
}
