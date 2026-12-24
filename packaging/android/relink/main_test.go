package main

import (
	"strings"
	"testing"
)

const gogioManifest = `<manifest>
	<uses-permission android:name="android.permission.INTERNET"/>
	<application android:label="Windgate">
		<activity android:name="org.gioui.GioActivity"/>
	</application>
</manifest>`

func TestPatch(t *testing.T) {
	message, err := patch(gogioManifest)

	if err != nil {
		t.Fatal(err)
	}

	for _, permission := range permissions {
		if !strings.Contains(message, `<uses-permission android:name="`+permission+`"/>`) {
			t.Errorf("missing permission %s", permission)
		}
	}

	svc := strings.Index(message, "com.northlighthq.windgate.SessionService")

	if svc < 0 || svc > strings.Index(message, appEnd) || svc < strings.Index(message, "<application") {
		t.Fatal("the service must sit inside <application>")
	}

	if !strings.Contains(message, `android:foregroundServiceType="specialUse"`) {
		t.Error("the service must declare its foreground type")
	}
}

func TestPatchRejectsUnknownLayout(t *testing.T) {
	if _, err := patch("<manifest/>"); err == nil {
		t.Fatal("expected an error for a manifest without the anchors")
	}
}
