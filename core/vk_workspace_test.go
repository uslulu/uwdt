package core

import (
	"reflect"
	"testing"
)

func TestParseHashesKeepsWorkspaceProvider(t *testing.T) {
	workspace := "https://calls.myteam.mail.ru/join/WorkSpace_1-2"
	input := workspace + "?source=web,https://vk.ru/call/join/Classic#fragment," + workspace +
		",https://calls.myteam.mail.ru/join/invalid/code,https://calls.myteam.mail.ru.evil/join/Other,Legacy"
	want := []string{workspace, "Classic", "Legacy"}
	if got := ParseHashes(input); !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseHashes() = %q, want %q", got, want)
	}
}
