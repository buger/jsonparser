package benchmark

import (
	"encoding/json"
	"testing"

	"github.com/mailru/easyjson/jlexer"
)

// Verifies: STK-REQ-001 [regression, issue #126]
func TestEncodingJSONBenchmarkPayloadTypesUseReflection(t *testing.T) {
	payloads := []struct {
		name  string
		value interface{}
	}{
		{"small", (*encodingJSONSmallPayload)(nil)},
		{"medium", (*encodingJSONMediumPayload)(nil)},
		{"medium person", (*encodingJSONCBPerson)(nil)},
		{"medium name", (*encodingJSONCBName)(nil)},
		{"medium github", (*encodingJSONCBGithub)(nil)},
		{"medium gravatar", (*encodingJSONCBGravatar)(nil)},
		{"medium avatar", (*encodingJSONCBAvatar)(nil)},
		{"large", (*encodingJSONLargePayload)(nil)},
		{"large user", (*encodingJSONDSUser)(nil)},
		{"large topics list", (*encodingJSONDSTopicsList)(nil)},
		{"large topic", (*encodingJSONDSTopic)(nil)},
	}

	for _, payload := range payloads {
		t.Run(payload.name, func(t *testing.T) {
			if _, ok := payload.value.(json.Unmarshaler); ok {
				t.Fatalf("%T implements json.Unmarshaler; encoding/json benchmark would use generated code", payload.value)
			}
			if _, ok := payload.value.(json.Marshaler); ok {
				t.Fatalf("%T implements json.Marshaler; encoding/json benchmark would use generated code", payload.value)
			}
		})
	}
}

// Verifies: STK-REQ-004 [regression]
// The archived easyjson decoder expected full_name and left fullName empty
// without reporting an error. Check the actual benchmark input outside timing.
func TestEasyJSONMediumBenchmarkFields(t *testing.T) {
	var want encodingJSONMediumPayload
	if err := json.Unmarshal(mediumFixture, &want); err != nil {
		t.Fatal(err)
	}
	l := &jlexer.Lexer{Data: mediumFixture}
	var got MediumPayload
	got.UnmarshalEasyJSON(l)
	if err := l.Error(); err != nil {
		t.Fatal(err)
	}
	if got.Person == nil || got.Person.Name == nil || got.Person.Github == nil || got.Person.Gravatar == nil {
		t.Fatal("missing profile fields")
	}
	if name := got.Person.Name.FullName; name == "" || name != want.Person.Name.FullName {
		t.Fatalf("fullName = %q, want %q", name, want.Person.Name.FullName)
	}
	if got.Person.Github.Followers != want.Person.Github.Followers || got.Company != nil || want.Company != nil {
		t.Fatal("expected matching follower counts and a null company")
	}
	avatars := want.Person.Gravatar.Avatars
	if len(got.Person.Gravatar.Avatars) != len(avatars) {
		t.Fatal("avatar count differs")
	}
	for i, a := range got.Person.Gravatar.Avatars {
		if a == nil || a.Url != avatars[i].Url {
			t.Fatalf("avatar %d did not match", i)
		}
	}
}
