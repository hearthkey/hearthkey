package authz

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

// A guardrail is the project grammar with every rule a forbid: an allow rule
// anywhere is guardrail_allows naming it, and a fault of the grammar is still
// permissions_invalid.
func TestValidateGuardrailDocument(t *testing.T) {
	for _, tc := range []struct {
		doc   string
		code  string
		index int
	}{
		{`[]`, "", 0},
		{`[{"subject":"secrets","action":["readValue"],"inverted":true,"conditions":{"environment":"prod"}}]`, "", 0},
		{`[{"subject":"environments","action":"delete","inverted":true},{"subject":"role","action":["edit"]}]`, "guardrail_allows", 1},
		{`[{"subject":"secrets","action":["readValue"],"inverted":true,"conditions":{"bogus":"x"}}]`, "permissions_invalid", 0},
	} {
		var d Document
		err := json.Unmarshal([]byte(tc.doc), &d)
		if err == nil {
			err = ValidateGuardrailDocument(d)
		}
		var coded *apierr.Error
		switch {
		case tc.code == "" && err != nil:
			t.Errorf("%s: %v", tc.doc, err)
		case tc.code != "" && (!errors.As(err, &coded) || coded.Code != tc.code):
			t.Errorf("%s: %v, want %s", tc.doc, err, tc.code)
		case tc.code == "guardrail_allows" && coded.Params["index"] != tc.index:
			t.Errorf("%s: params %+v", tc.doc, coded.Params)
		}
	}
}
