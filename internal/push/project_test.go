package push

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// Guards against a push that opens the lead instead of its project, and against
// one that an app without projects cannot open at all: it reads pane_id. The
// apps' tests read the same sample.
func TestProjectPushIsTheSample(t *testing.T) {
	b, err := os.ReadFile("../projects/testdata/push.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(Notification{
		EventID: "project:p3k9:7", PaneID: "w3:p6", ProjectID: "p3k9", Kind: KindProject, Agent: "Garden site",
		Text: "Garden site asks: Keep the blog?", NeedsYou: true, Computer: "home",
	}.Payload())
	if err != nil {
		t.Fatal(err)
	}
	var want, is any
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &is); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(is, want) {
		t.Errorf("the push is\n%s\nthe sample\n%s", got, b)
	}
}
